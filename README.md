# RAFT Distributed Network System

Six Go projects that lead to a Dropbox-like file service. It keeps working when some of its servers fail. I wrote them for CSE 224, Graduate Networked Systems, at UC San Diego in spring 2024.

| **The finished file service** | **How RAFT protects a write** |
|:---:|:---:|
| <img src="images/guide/surfstore-overview.gif" width="390" alt="Animation: a client stores blocks on block servers and the version on metadata servers, and a second client downloads the file"> | <img src="images/guide/raft-write.gif" width="390" alt="Animation: the leader logs an update, copies it to a follower, commits it with 2 of 3 servers, and later brings the failed follower up to date"> |

The [visual guide](#visual-guide) below explains the ideas step by step.

## Projects

| # | Project | What I implemented |
|---|---|---|
| 1 | [Local sort](go_local_sort_practice) | Sorting 100-byte binary records on one machine |
| 2 | [Distributed sort](distributed_sort) | Servers that exchange records over TCP, then sort their own share |
| 3 | [TritonHTTP](HTTP_server) | A web server for part of HTTP/1.1, with several sites and reused connections |
| 4 | [SurfStore, phase 1](Surfstore_phase1) | File sync with blocks, hashes and version numbers over gRPC |
| 5 | [SurfStore, phase 2](Surfstore_phase2) | Many block servers, chosen by consistent hashing |
| 6 | [SurfStore with RAFT](Surfstore_final) | Several metadata servers, kept in agreement by RAFT log replication |

**Leader election is not implemented.** The project was designed that way: a leader is chosen from outside with `SetLeader`. See [known limits](#known-limits).

## Visual guide

I made these animations while relearning the course, and I hope they help you too. Feel free to use them in your own notes or slides. If you do, a link to this repo would be lovely. 😊 To go deeper into RAFT, the [official RAFT site](https://raft.github.io/) has the paper and an interactive demo.

All six projects deal with the same three questions: how do machines talk, which machine keeps which data, and how do copies stay the same?

### Sorting on many machines (project 2)

**What if the data does not fit on one machine?** Give each server a range of keys. Once every record is with its owner, the servers no longer need each other. No final merge is needed, because the ranges never overlap.

The hard part is the network. TCP delivers bytes in order, but it does not know what a record is. The program has to find where each one ends, and it has to know when every other server has finished sending.

| **Divide by key, then sort** | **Where does a message end?** |
|:---:|:---:|
| <img src="images/guide/distributed-sort.gif" width="390" alt="Animation: records are colored by their first two bits, sent to the owner, and sorted there"> | <img src="images/guide/tcp-framing.gif" width="390" alt="Animation: three messages arrive in pieces of other sizes, and the receiver collects 101 bytes for each"> |

### A web server (project 3)

**What does a browser really send?** A few lines of text. HTTP solves the problem from project 2 in its own way: an empty line ends the headers, and `Content-Length` tells how long the file is. That is why one connection can carry many requests.

The path in a request comes from a stranger, so the server checks that it still points inside the folder of the site.

| **One connection, several requests** |
|:---:|
| <img src="images/guide/http.gif" width="390" alt="Animation: a request, the file lookup, the response, and a second request on the same connection"> |

### File sync (project 4)

**How do you sync a file without sending all of it?** Name every block by the hash of its content. If the hash is the same, the content is the same, so there is nothing to send.

Blocks never change, because a new content gets a new name. Only one small record changes: the list of hashes that makes up the newest version. The client uploads the blocks first and the record last, so others never see half a file.

| **Change one block, send one block** | **Two people edit at once** |
|:---:|:---:|
| <img src="images/guide/blocks-and-hashes.gif" width="390" alt="Animation: editing one block changes one hash, and only that block is uploaded"> | <img src="images/guide/version-conflict.gif" width="390" alt="Animation: two clients create version 6, the first one is accepted, and the second downloads that version"> |

### Many block servers (project 5)

**Which server keeps which block?** Everyone should be able to work it out alone, without asking a central list. Taking the hash modulo the number of servers does that, until the number changes. Then almost every block has a new home. On a ring, a new server only takes over the blocks just before it.

| **Add a server, move little** |
|:---:|
| <img src="images/guide/consistent-hashing.gif" width="390" alt="Animation: blocks go clockwise to the next server, and adding server D moves 3 of 12 blocks instead of 9"> |

### RAFT (project 6)

**How can several servers act like one that never fails?** If they start the same and apply the same updates in the same order, they end up the same. So RAFT only has to keep one thing equal: the log of updates.

A write counts once a majority has stored it. Half is not enough, because two halves could decide different things. Two majorities always share a server, and that server remembers.

| **Why a majority?** | **The old leader returns** |
|:---:|:---:|
| <img src="images/guide/raft-majority.gif" width="390" alt="Animation: two of five servers may fail, three may not, and any two majorities share a server"> | <img src="images/guide/raft-terms.gif" width="390" alt="Animation: a leader that was cut off returns with an old term, is rejected, and becomes a follower"> |

Failures can leave different entries at the end of the logs. The leader never changes its own log. It finds the last entry that both agree on, and replaces what follows.

| **Repairing a log that differs** |
|:---:|
| <img src="images/guide/raft-log-repair.gif" width="390" alt="Animation: the leader steps back until the terms match, then overwrites the entries that differ"> |

The code for this part is in [`RaftSurfstoreServer.go`](Surfstore_final/pkg/surfstore/RaftSurfstoreServer.go) and [`RaftUtils.go`](Surfstore_final/pkg/surfstore/RaftUtils.go).

## Run it

You need [Go](https://go.dev/dl/) 1.22 or newer, and a C compiler for SurfStore. Each project is its own module, so run commands inside its folder. Its README has the details.

To try the finished file service, open a terminal for each of the first four commands:

```bash
cd Surfstore_final
make run-blockstore      # terminal 1
make IDX=0 run-raft      # terminal 2
make IDX=1 run-raft      # terminal 3
make IDX=2 run-raft      # terminal 4
```

Then choose a leader and sync a folder:

```bash
make IDX=0 set-leader
mkdir dataA dataB
echo "hello" > dataA/note.txt
go run cmd/SurfstoreClientExec/main.go -f example_config.txt dataA 4096
go run cmd/SurfstoreClientExec/main.go -f example_config.txt dataB 4096
cat dataB/note.txt
```

Now stop the leader in terminal 2 with Ctrl+C, run `make IDX=1 set-leader`, and sync again. The files are still there.

`make test` runs the tests, including killed servers, lost majorities and updates at the same time.

## Known limits

- **No leader election.** Servers do not notice that the leader is gone. Someone has to choose the next one, and it should be up to date: full RAFT refuses a leader that lacks committed entries, `SetLeader` does not.
- **Everything is kept in memory.** A server that is restarted starts empty and gets the log from the leader.
- **Block servers have no copies.** RAFT protects the file versions, not the blocks. If a block server is lost, so are its blocks.
- **Blocks do not move** when the set of block servers changes.

## Credits

The course staff provided the starter code, the sort utilities and the project specifications. Each project was first a separate repository. In the history, the starter code is the first commit of each project, and my own commits follow with their original dates.

If you are taking the course, please write your own solution first.
