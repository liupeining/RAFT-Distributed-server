// SurfstoreSetLeaderExec makes one of the metadata servers the leader. The
// servers do not elect a leader themselves.
package main

import (
	"context"
	"cse224/proj5/pkg/surfstore"
	"flag"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"
)

func main() {
	configFile := flag.String("f", "", "(required) Config file")
	id := flag.Int("i", -1, "(required) Server ID, starting at 0")
	flag.Parse()

	config := surfstore.LoadRaftConfigFile(*configFile)
	if *id < 0 || *id >= len(config.RaftAddrs) {
		log.Fatalf("Server ID must be between 0 and %d", len(config.RaftAddrs)-1)
	}

	conn, err := grpc.Dial(config.RaftAddrs[*id], grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := surfstore.NewRaftSurfstoreClient(conn).SetLeader(ctx, &emptypb.Empty{}); err != nil {
		log.Fatalf("Could not make server %d the leader: %v", *id, err)
	}
	log.Printf("Server %d is the leader", *id)
}
