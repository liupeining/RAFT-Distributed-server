package surfstore

import (
	context "context"
	"log"
	"sync"

	grpc "google.golang.org/grpc"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
)

// RaftSurfstore is a metadata server that keeps its file versions in agreement
// with its peers through a replicated log.
//
// Lock order: serverStatusMutex before raftStateMutex.
type RaftSurfstore struct {
	serverStatus      ServerStatus
	serverStatusMutex *sync.RWMutex
	term              int64
	log               []*UpdateOperation
	id                int64
	metaStore         *MetaStore
	commitIndex       int64

	raftStateMutex *sync.RWMutex

	rpcConns   []*grpc.ClientConn
	grpcServer *grpc.Server

	peers       []string
	lastApplied int64
	results     []*Version // results[i] is the outcome of applying log[i]

	nextIndex  []int64 // next log entry to send to each peer
	matchIndex []int64 // last log entry known to be stored on each peer
	/*--------------- Chaos Monkey --------------*/
	unreachableFrom map[int64]bool
	UnimplementedRaftSurfstoreServer
}

func (s *RaftSurfstore) GetFileInfoMap(ctx context.Context, empty *emptypb.Empty) (*FileInfoMap, error) {
	if err := s.confirmLeadership(ctx); err != nil {
		return nil, err
	}
	return s.metaStore.GetFileInfoMap(ctx, empty)
}

func (s *RaftSurfstore) GetBlockStoreMap(ctx context.Context, hashes *BlockHashes) (*BlockStoreMap, error) {
	if err := s.confirmLeadership(ctx); err != nil {
		return nil, err
	}
	return s.metaStore.GetBlockStoreMap(ctx, hashes)
}

func (s *RaftSurfstore) GetBlockStoreAddrs(ctx context.Context, empty *emptypb.Empty) (*BlockStoreAddrs, error) {
	if err := s.confirmLeadership(ctx); err != nil {
		return nil, err
	}
	return s.metaStore.GetBlockStoreAddrs(ctx, empty)
}

// UpdateFile adds the update to the log and answers once a majority has stored
// it. Without a majority it keeps trying until the client gives up. In that
// case the entry stays in the log and may still be committed later.
func (s *RaftSurfstore) UpdateFile(ctx context.Context, filemeta *FileMetaData) (*Version, error) {
	index, entry, err := s.appendToLog(filemeta)
	if err != nil {
		return nil, err
	}

	for {
		s.replicateToAll(ctx)

		s.raftStateMutex.RLock()
		ours := index < int64(len(s.log)) && s.log[index] == entry
		if ours && s.lastApplied >= index {
			result := s.results[index]
			s.raftStateMutex.RUnlock()
			return result, nil
		}
		s.raftStateMutex.RUnlock()

		if !ours {
			return nil, ErrNotLeader
		}
		if err := s.waitToRetry(ctx); err != nil {
			return nil, err
		}
	}
}

// AppendEntries follows the receiver rules in figure 2 of the RAFT paper:
//  1. Reply false if term < currentTerm.
//  2. Reply false if the log has no entry at prevLogIndex with prevLogTerm.
//  3. If an existing entry conflicts with a new one, delete it and all that follow.
//  4. Append any new entries not already in the log.
//  5. If leaderCommit > commitIndex, set commitIndex to
//     min(leaderCommit, index of last new entry).
func (s *RaftSurfstore) AppendEntries(ctx context.Context, input *AppendEntryInput) (*AppendEntryOutput, error) {
	s.serverStatusMutex.Lock()
	defer s.serverStatusMutex.Unlock()
	s.raftStateMutex.Lock()
	defer s.raftStateMutex.Unlock()

	if s.serverStatus == ServerStatus_CRASHED {
		return nil, ErrServerCrashed
	}
	if s.unreachableFrom[input.LeaderId] {
		return nil, ErrServerCrashedUnreachable
	}

	// A higher term means that there is a newer leader
	if input.Term > s.term {
		s.term = input.Term
		s.serverStatus = ServerStatus_FOLLOWER
	}
	output := &AppendEntryOutput{ServerId: s.id, Term: s.term, Success: false, MatchedIndex: -1}

	// 1.
	if input.Term < s.term {
		return output, nil
	}
	// 2.
	if input.PrevLogIndex >= int64(len(s.log)) ||
		input.PrevLogIndex >= 0 && s.log[input.PrevLogIndex].Term != input.PrevLogTerm {
		return output, nil
	}
	// 3. and 4.
	for i, entry := range input.Entries {
		index := input.PrevLogIndex + 1 + int64(i)
		if index < int64(len(s.log)) && s.log[index].Term == entry.Term {
			continue
		}
		s.log = append(s.log[:index:index], input.Entries[i:]...)
		break
	}
	// 5.
	lastNewEntry := input.PrevLogIndex + int64(len(input.Entries))
	if commit := min(input.LeaderCommit, lastNewEntry); commit > s.commitIndex {
		s.commitIndex = commit
		s.applyCommitted()
	}

	output.Success = true
	output.MatchedIndex = lastNewEntry
	return output, nil
}

// SetLeader starts a new term with this server as the leader. An empty log entry
// lets the leader commit entries that earlier leaders left behind.
func (s *RaftSurfstore) SetLeader(ctx context.Context, _ *emptypb.Empty) (*Success, error) {
	s.serverStatusMutex.Lock()
	if s.serverStatus == ServerStatus_CRASHED {
		s.serverStatusMutex.Unlock()
		return &Success{Flag: false}, ErrServerCrashed
	}
	s.serverStatus = ServerStatus_LEADER

	s.raftStateMutex.Lock()
	s.term++
	for i := range s.peers {
		s.nextIndex[i] = int64(len(s.log))
		s.matchIndex[i] = -1
	}
	s.log = append(s.log, &UpdateOperation{Term: s.term})
	log.Printf("Server %d is the leader of term %d", s.id, s.term)
	s.raftStateMutex.Unlock()
	s.serverStatusMutex.Unlock()

	s.replicateToAll(ctx)
	return &Success{Flag: true}, nil
}

func (s *RaftSurfstore) SendHeartbeat(ctx context.Context, _ *emptypb.Empty) (*Success, error) {
	if err := s.checkStatus(); err != nil {
		return nil, err
	}
	s.replicateToAll(ctx)
	return &Success{Flag: true}, nil
}

// ========== DO NOT MODIFY BELOW THIS LINE =====================================
func (s *RaftSurfstore) MakeServerUnreachableFrom(ctx context.Context, servers *UnreachableFromServers) (*Success, error) {
	s.raftStateMutex.Lock()
	if len(servers.ServerIds) == 0 {
		s.unreachableFrom = make(map[int64]bool)
		log.Printf("Server %d is reachable from all servers", s.id)
	} else {
		for _, serverId := range servers.ServerIds {
			s.unreachableFrom[serverId] = true
		}
		log.Printf("Server %d is unreachable from %v", s.id, s.unreachableFrom)
	}

	s.raftStateMutex.Unlock()

	return &Success{Flag: true}, nil
}

func (s *RaftSurfstore) Crash(ctx context.Context, _ *emptypb.Empty) (*Success, error) {
	s.serverStatusMutex.Lock()
	s.serverStatus = ServerStatus_CRASHED
	log.Printf("Server %d is crashed", s.id)
	s.serverStatusMutex.Unlock()

	return &Success{Flag: true}, nil
}

func (s *RaftSurfstore) Restore(ctx context.Context, _ *emptypb.Empty) (*Success, error) {
	s.serverStatusMutex.Lock()
	s.serverStatus = ServerStatus_FOLLOWER
	s.serverStatusMutex.Unlock()

	s.raftStateMutex.Lock()
	s.unreachableFrom = make(map[int64]bool)
	s.raftStateMutex.Unlock()

	log.Printf("Server %d is restored to follower and reachable from all servers", s.id)

	return &Success{Flag: true}, nil
}

func (s *RaftSurfstore) GetInternalState(ctx context.Context, empty *emptypb.Empty) (*RaftInternalState, error) {
	fileInfoMap, _ := s.metaStore.GetFileInfoMap(ctx, empty)
	s.serverStatusMutex.RLock()
	s.raftStateMutex.RLock()
	state := &RaftInternalState{
		Status:      s.serverStatus,
		Term:        s.term,
		CommitIndex: s.commitIndex,
		Log:         s.log,
		MetaMap:     fileInfoMap,
	}
	s.raftStateMutex.RUnlock()
	s.serverStatusMutex.RUnlock()

	return state, nil
}

var _ RaftSurfstoreInterface = new(RaftSurfstore)
