package SurfTest

import (
	"testing"

	emptypb "google.golang.org/protobuf/types/known/emptypb"
)

// An edit only uploads the blocks that changed. The other client must still
// receive the complete new version.
func TestEditedFileReachesTheOtherClient(t *testing.T) {
	cfgPath := "./config_files/3nodes.txt"
	test := InitTest(cfgPath)
	defer EndTest(test)
	test.Clients[0].SetLeader(test.Context, &emptypb.Empty{})

	worker1 := InitDirectoryWorker("test0", SRC_PATH)
	worker2 := InitDirectoryWorker("test1", SRC_PATH)
	defer worker1.CleanUp()
	defer worker2.CleanUp()

	file := "multi_file1.txt"
	if err := worker1.AddFile(file); err != nil {
		t.Fatal(err)
	}
	sync := func(directory string) {
		t.Helper()
		if err := SyncClient("localhost:8080", directory, BLOCK_SIZE, cfgPath); err != nil {
			t.Fatal(err)
		}
	}
	compare := func() {
		t.Helper()
		if same, err := SameFile("test0/"+file, "test1/"+file); err != nil || !same {
			t.Fatalf("the two clients have different files: %v", err)
		}
	}

	sync("test0")
	sync("test1")
	compare()

	if err := worker1.UpdateFile(file, "one more line"); err != nil {
		t.Fatal(err)
	}
	sync("test0")
	sync("test1")
	compare()
}
