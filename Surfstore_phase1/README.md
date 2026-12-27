# SurfStore, phase 1

Syncs a folder between computers, like Dropbox. The programs talk to each other with gRPC.

![Animation: editing one block of a file changes one hash](../images/guide/blocks-and-hashes.gif)

| Part | What it keeps |
|---|---|
| Block server | The content: blocks, each stored under its SHA-256 hash |
| Metadata server | For each file: its name, version number and list of hashes |
| Client | A local `index.db` with the versions from the last sync |

On every sync, the client looks for local changes, compares versions with the server, and uploads or downloads what is newer. If two clients change the same file, the first sync wins, and the other client gets that version. A deleted file is stored as a new version with the hash list `"0"`.

This phase uploads all blocks of a changed file. The [final version](../Surfstore_final) only uploads blocks that the servers do not have.

## Run it

You need a C compiler for the SQLite library. Start both servers in one program:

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

The code is in [`pkg/surfstore`](pkg/surfstore). The sync logic is in `SurfstoreUtils.go`.
