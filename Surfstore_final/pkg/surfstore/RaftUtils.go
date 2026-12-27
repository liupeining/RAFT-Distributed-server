package surfstore

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"

	grpc "google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type RaftConfig struct {
	RaftAddrs  []string
	BlockAddrs []string
}

func LoadRaftConfigFile(filename string) (cfg RaftConfig) {
	configFD, e := os.Open(filename)
	if e != nil {
		log.Fatal("Error Open config file:", e)
	}
	defer configFD.Close()

	configReader := bufio.NewReader(configFD)
	decoder := json.NewDecoder(configReader)

	if err := decoder.Decode(&cfg); err == io.EOF {
		return
	} else if err != nil {
		log.Fatal(err)
	}
	return
}

func NewRaftServer(id int64, config RaftConfig) (*RaftSurfstore, error) {
	conns := make([]*grpc.ClientConn, 0)
	for _, addr := range config.RaftAddrs {
		conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return nil, err
		}
		conns = append(conns, conn)
	}

	serverStatusMutex := sync.RWMutex{}
	raftStateMutex := sync.RWMutex{}

	server := RaftSurfstore{
		serverStatus:      ServerStatus_FOLLOWER,
		serverStatusMutex: &serverStatusMutex,
		term:              0,
		metaStore:         NewMetaStore(config.BlockAddrs),
		log:               make([]*UpdateOperation, 0),

		id:          id,
		commitIndex: -1,

		unreachableFrom: make(map[int64]bool),
		grpcServer:      grpc.NewServer(),
		rpcConns:        conns,

		raftStateMutex: &raftStateMutex,

		peers:       config.RaftAddrs,
		lastApplied: -1,

		nextIndex:  make([]int64, len(config.RaftAddrs)),
		matchIndex: make([]int64, len(config.RaftAddrs)),
	}

	return &server, nil
}

func ServeRaftServer(server *RaftSurfstore) error {
	RegisterRaftSurfstoreServer(server.grpcServer, server)

	log.Println("Successfully started the RAFT server with id:", server.id)
	l, e := net.Listen("tcp", server.peers[server.id])

	if e != nil {
		return e
	}

	return server.grpcServer.Serve(l)
}

func (s *RaftSurfstore) checkStatus() error {
	s.serverStatusMutex.RLock()
	serverStatus := s.serverStatus
	s.serverStatusMutex.RUnlock()

	if serverStatus == ServerStatus_CRASHED {
		return ErrServerCrashed
	}

	if serverStatus != ServerStatus_LEADER {
		return ErrNotLeader
	}

	return nil
}

// appendToLog adds an entry to the leader's log and returns its index.
func (s *RaftSurfstore) appendToLog(filemeta *FileMetaData) (int64, *UpdateOperation, error) {
	s.serverStatusMutex.RLock()
	defer s.serverStatusMutex.RUnlock()

	if s.serverStatus == ServerStatus_CRASHED {
		return 0, nil, ErrServerCrashed
	}
	if s.serverStatus != ServerStatus_LEADER {
		return 0, nil, ErrNotLeader
	}

	s.raftStateMutex.Lock()
	defer s.raftStateMutex.Unlock()
	entry := &UpdateOperation{Term: s.term, FileMetaData: filemeta}
	s.log = append(s.log, entry)
	return int64(len(s.log)) - 1, entry, nil
}

// confirmLeadership returns once a majority still accepts this server as the
// leader, so that a replaced leader never answers with old data.
func (s *RaftSurfstore) confirmLeadership(ctx context.Context) error {
	for {
		if err := s.checkStatus(); err != nil {
			return err
		}
		if s.replicateToAll(ctx) {
			return nil
		}
		if err := s.waitToRetry(ctx); err != nil {
			return err
		}
	}
}

// waitToRetry returns an error if there is no point in trying again.
func (s *RaftSurfstore) waitToRetry(ctx context.Context) error {
	if err := s.checkStatus(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(retryInterval):
		return nil
	}
}

// replicateToAll brings every reachable follower up to date and commits what a
// majority has stored. It reports whether a majority answered. With nothing new
// to send, it acts as a heartbeat.
func (s *RaftSurfstore) replicateToAll(ctx context.Context) bool {
	replies := make(chan bool, len(s.peers))
	for i := range s.peers {
		peerId := int64(i)
		if peerId == s.id {
			replies <- true
			continue
		}
		go func() { replies <- s.replicateTo(ctx, peerId) }()
	}

	accepted := 0
	for range s.peers {
		if <-replies {
			accepted++
		}
	}
	s.commitReplicated()
	return accepted > len(s.peers)/2
}

// replicateTo sends the follower everything it is missing. If the logs do not
// match, it steps back one entry at a time until they do.
func (s *RaftSurfstore) replicateTo(ctx context.Context, peerId int64) bool {
	client := NewRaftSurfstoreClient(s.rpcConns[peerId])
	for {
		input := s.nextAppendEntries(peerId)
		if input == nil {
			return false
		}

		callCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
		reply, err := client.AppendEntries(callCtx, input)
		cancel()
		if err != nil {
			return false // crashed or unreachable
		}
		if reply.Term > input.Term {
			s.stepDown(reply.Term)
			return false
		}

		s.raftStateMutex.Lock()
		if s.term != input.Term {
			s.raftStateMutex.Unlock()
			return false
		}
		if reply.Success {
			stored := input.PrevLogIndex + int64(len(input.Entries))
			s.matchIndex[peerId] = max(s.matchIndex[peerId], stored)
			s.nextIndex[peerId] = s.matchIndex[peerId] + 1
			s.raftStateMutex.Unlock()
			return true
		}
		// Another request may have moved nextIndex already
		if s.nextIndex[peerId] == input.PrevLogIndex+1 && s.nextIndex[peerId] > 0 {
			s.nextIndex[peerId]--
		}
		s.raftStateMutex.Unlock()
	}
}

// nextAppendEntries builds the next message for a follower. It returns nil if
// this server is not the leader or cannot reach the follower.
func (s *RaftSurfstore) nextAppendEntries(peerId int64) *AppendEntryInput {
	s.serverStatusMutex.RLock()
	defer s.serverStatusMutex.RUnlock()
	s.raftStateMutex.RLock()
	defer s.raftStateMutex.RUnlock()

	if s.serverStatus != ServerStatus_LEADER || s.unreachableFrom[peerId] {
		return nil
	}
	prevLogIndex := s.nextIndex[peerId] - 1
	prevLogTerm := int64(0)
	if prevLogIndex >= 0 {
		prevLogTerm = s.log[prevLogIndex].Term
	}
	return &AppendEntryInput{
		Term:         s.term,
		LeaderId:     s.id,
		PrevLogTerm:  prevLogTerm,
		PrevLogIndex: prevLogIndex,
		Entries:      append([]*UpdateOperation(nil), s.log[prevLogIndex+1:]...),
		LeaderCommit: s.commitIndex,
	}
}

// stepDown makes this server a follower after it has seen a higher term.
func (s *RaftSurfstore) stepDown(term int64) {
	s.serverStatusMutex.Lock()
	defer s.serverStatusMutex.Unlock()
	s.raftStateMutex.Lock()
	defer s.raftStateMutex.Unlock()

	if term <= s.term {
		return
	}
	s.term = term
	if s.serverStatus == ServerStatus_LEADER {
		s.serverStatus = ServerStatus_FOLLOWER
		log.Printf("Server %d steps down: term %d has a new leader", s.id, term)
	}
}

// commitReplicated commits the newest entry that a majority has stored. Only
// entries of the current term count (section 5.4.2 of the RAFT paper). Earlier
// entries are committed along with them.
func (s *RaftSurfstore) commitReplicated() {
	s.serverStatusMutex.RLock()
	defer s.serverStatusMutex.RUnlock()
	s.raftStateMutex.Lock()
	defer s.raftStateMutex.Unlock()

	if s.serverStatus != ServerStatus_LEADER {
		return
	}
	for index := int64(len(s.log)) - 1; index > s.commitIndex && s.log[index].Term == s.term; index-- {
		stored := 1 // the leader itself
		for peerId := range s.peers {
			if int64(peerId) != s.id && s.matchIndex[peerId] >= index {
				stored++
			}
		}
		if stored > len(s.peers)/2 {
			s.commitIndex = index
			s.applyCommitted()
			return
		}
	}
}

// applyCommitted applies committed entries to the file versions, in log order.
// The caller holds raftStateMutex.
func (s *RaftSurfstore) applyCommitted() {
	for s.lastApplied < s.commitIndex {
		result := &Version{Version: -1}
		if filemeta := s.log[s.lastApplied+1].FileMetaData; filemeta != nil {
			result, _ = s.metaStore.UpdateFile(context.Background(), filemeta)
		}
		s.results = append(s.results, result)
		s.lastApplied++
	}
}
