# SurfStore, phase 2

[Phase 1](../Surfstore_phase1) with many block servers. Consistent hashing decides which server keeps which block.

![Animation: blocks belong to the next server on the ring, and a new server only takes over a few of them](../images/guide/consistent-hashing.gif)

The name of each block server is hashed with SHA-256, just like the blocks. A block belongs to the first server with a larger hash, or to the first server on the ring if there is none. The metadata server works this out and tells the client where each block belongs.

The code is in [`ConsistentHashRing.go`](pkg/surfstore/ConsistentHashRing.go).

## Run it

To start everything in one program with a single block server:

```bash
make run-both
```

Then sync two folders from another terminal. The last number is the block size in bytes.

```bash
mkdir dataA dataB
echo "hello" > dataA/note.txt
go run cmd/SurfstoreClientExec/main.go localhost:8081 dataA 4096
go run cmd/SurfstoreClientExec/main.go localhost:8081 dataB 4096
cat dataB/note.txt
```

To use two block servers, run each of these in its own terminal instead, and sync with `localhost:8080`:

```bash
go run cmd/SurfstoreServerExec/main.go -s block -p 8081 -l
go run cmd/SurfstoreServerExec/main.go -s block -p 8082 -l
go run cmd/SurfstoreServerExec/main.go -s meta -l localhost:8081 localhost:8082
```

This command shows which server has which block:

```bash
go run cmd/SurfstorePrintBlockMapping/main.go localhost:8080 dataA 4096
```
