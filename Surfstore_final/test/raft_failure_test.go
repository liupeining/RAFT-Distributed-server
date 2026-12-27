package SurfTest

import (
	"context"
	"cse224/proj5/pkg/surfstore"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/emptypb"
)

func shortContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 2*time.Second)
}

func update(test TestInfo, server int, version int32, hash string) (*surfstore.Version, error) {
	ctx, cancel := shortContext()
	defer cancel()
	return test.Clients[server].UpdateFile(ctx, &surfstore.FileMetaData{
		Filename: "file", Version: version, BlockHashList: []string{hash},
	})
}

func startWithLeader(t *testing.T) TestInfo {
	test := InitTest("./config_files/3nodes.txt")
	if _, err := test.Clients[0].SetLeader(test.Context, &emptypb.Empty{}); err != nil {
		EndTest(test)
		t.Fatal(err)
	}
	return test
}

func TestLeaderSurvivesAKilledFollower(t *testing.T) {
	test := startWithLeader(t)
	defer EndTest(test)

	// The Raft servers are the last processes to be started
	follower := test.Procs[len(test.Procs)-1]
	_ = follower.Process.Kill()
	_ = follower.Wait()

	for version := int32(1); version <= 2; version++ {
		if result, err := update(test, 0, version, "hash"); err != nil || result.Version != version {
			t.Fatalf("version %d: got %v, %v", version, result, err)
		}
	}
}

func TestNoCommitWithoutAMajority(t *testing.T) {
	test := startWithLeader(t)
	defer EndTest(test)

	for _, follower := range test.Clients[1:] {
		_, _ = follower.Crash(test.Context, &emptypb.Empty{})
	}
	if result, err := update(test, 0, 1, "hash"); err == nil {
		t.Fatalf("update succeeded without a majority: %v", result)
	}

	// Once the followers are back, the leader works again and they catch up
	for _, follower := range test.Clients[1:] {
		_, _ = follower.Restore(test.Context, &emptypb.Empty{})
	}
	if result, err := update(test, 0, 2, "hash"); err != nil || result.Version != 2 {
		t.Fatalf("after recovery: got %v, %v", result, err)
	}
	if _, err := test.Clients[0].SendHeartbeat(test.Context, &emptypb.Empty{}); err != nil {
		t.Fatal(err)
	}
	leader, _ := test.Clients[0].GetInternalState(test.Context, &emptypb.Empty{})
	for i, client := range test.Clients {
		state, err := client.GetInternalState(test.Context, &emptypb.Empty{})
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Log) != len(leader.Log) || state.MetaMap.FileInfoMap["file"].GetVersion() != 2 {
			t.Errorf("server %d did not catch up: %v", i, state)
		}
	}
}

func TestVersionConflictIsReported(t *testing.T) {
	test := startWithLeader(t)
	defer EndTest(test)

	if result, err := update(test, 0, 1, "first"); err != nil || result.Version != 1 {
		t.Fatalf("got %v, %v", result, err)
	}
	if result, err := update(test, 0, 1, "second"); err != nil || result.Version != -1 {
		t.Fatalf("conflicting update: got %v, %v, want version -1", result, err)
	}
}

func TestOldLeaderStepsDown(t *testing.T) {
	test := startWithLeader(t)
	defer EndTest(test)

	if _, err := test.Clients[1].SetLeader(test.Context, &emptypb.Empty{}); err != nil {
		t.Fatal(err)
	}
	// Both leaders are now in play: the new one must win, whichever term it started with
	if _, err := test.Clients[1].SendHeartbeat(test.Context, &emptypb.Empty{}); err != nil {
		t.Fatal(err)
	}
	if result, err := update(test, 0, 1, "hash"); err == nil {
		t.Fatalf("old leader accepted an update: %v", result)
	}
	if result, err := update(test, 1, 1, "hash"); err != nil || result.Version != 1 {
		t.Fatalf("new leader: got %v, %v", result, err)
	}
}

func TestConcurrentUpdates(t *testing.T) {
	test := startWithLeader(t)
	defer EndTest(test)

	const n = 8
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			ctx, cancel := shortContext()
			defer cancel()
			_, err := test.Clients[0].UpdateFile(ctx, &surfstore.FileMetaData{
				Filename: string(rune('a' + i)), Version: 1, BlockHashList: []string{"hash"},
			})
			errs <- err
		}(i)
	}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	_, _ = test.Clients[0].SendHeartbeat(test.Context, &emptypb.Empty{})
	for i, client := range test.Clients {
		state, err := client.GetInternalState(test.Context, &emptypb.Empty{})
		if err != nil {
			t.Fatal(err)
		}
		if len(state.MetaMap.FileInfoMap) != n {
			t.Errorf("server %d has %d files, want %d", i, len(state.MetaMap.FileInfoMap), n)
		}
	}
}
