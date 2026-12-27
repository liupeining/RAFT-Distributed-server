# SurfStore with RAFT

The final version of the file service. Several metadata servers keep the file versions in agreement with RAFT log replication, so losing one of three does not stop the service.

![Animation: an update is logged, copied to a majority, committed, and later sent to a server that was down](../images/guide/raft-write.gif)

## How a write works

1. The client tries the metadata servers until it finds the leader.
2. The leader adds the update to its log and sends it to the followers with `AppendEntries`.
3. Once a majority has stored it, the leader commits it, applies it to the file versions, and answers the client.
4. The next message to the followers tells them what is committed. The same message, without new entries, is the heartbeat. A follower that was down gets the entries it missed in this way, too. The [main README](../README.md#raft-project-6) shows what is inside.

Before the leader answers a read, it checks that a majority still follows it. A leader that has been replaced can therefore never answer with old versions.

## Run it

The [main README](../README.md#run-it) shows how to start the servers and sync a folder. `example_config.txt` lists the addresses.

| Command | What it does |
|---|---|
| `make run-blockstore` | Starts the block server on port 8080 |
| `make IDX=0 run-raft` | Starts metadata server 0. Use 1 and 2 for the others |
| `make IDX=0 set-leader` | Makes server 0 the leader |
| `make test` | Builds the programs and runs all tests |
| `make TEST_REGEX=Majority specific-test` | Runs the tests with a matching name |

## Code

Everything is in [`pkg/surfstore`](pkg/surfstore).

| File | Role |
|---|---|
| `RaftSurfstoreServer.go` | Requests to a metadata server: reads, updates, `AppendEntries`, `SetLeader` |
| `RaftUtils.go` | Replication, commits, and stepping down for a newer leader |
| `MetaStore.go`, `BlockStore.go` | File versions and blocks |
| `ConsistentHashRing.go` | Which block server keeps which block |
| `SurfstoreUtils.go` | Sync logic of the client |
| `SurfStore.proto` | The gRPC messages and services |

After changing `SurfStore.proto`, generate the Go code again:

```bash
protoc --proto_path=. --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative pkg/surfstore/SurfStore.proto
```
