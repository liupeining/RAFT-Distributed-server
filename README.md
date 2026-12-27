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

All six projects deal with the same three questions: how do machines talk, which machine keeps which data, and how do copies stay the same? Each project solves one problem and leaves the next one open:

| Project | Problem | Idea | Still open |
|---|---|---|---|
| 1. Local sort | Put records in order | Read, sort, write | The data has to fit on one machine |
| 2. Distributed sort | Too much data for one machine | Give each server a range of keys | The servers only understand each other |
| 3. TritonHTTP | Talk to any browser | A shared format: HTTP | Clients can only read files |
| 4. SurfStore, phase 1 | Many clients change the same files | Blocks, hashes and versions | One server keeps all the blocks |
| 5. SurfStore, phase 2 | Too many blocks for one server | Consistent hashing | One server keeps all the records |
| 6. SurfStore with RAFT | If that server fails, everything stops | Several copies, kept the same by RAFT | See [what real systems do](#what-real-systems-do) |

### Sorting on many machines (project 2)

Project 1 reads a whole file into memory and sorts it there.

**What if the data does not fit on one machine?** Give each server a range of keys. Once every record is with its owner, the servers no longer need each other. No final merge is needed, because the ranges never overlap.

The hard part is the network. TCP delivers bytes in order, but it does not know what a record is. The program has to find where each one ends, and it has to know when every other server has finished sending.

| **Divide by key, then sort** | **Where does a message end?** |
|:---:|:---:|
| <img src="images/guide/distributed-sort.gif" width="390" alt="Animation: the first two bits of each number tell which server owns it, the numbers are sent there, and every server sorts its own"> | <img src="images/guide/tcp-framing.gif" width="390" alt="Animation: three messages arrive in pieces of other sizes, and the receiver collects 101 bytes for each"> |

### A web server (project 3)

In project 2, both ends of every connection run the same program, so they always understand each other. A web server talks to programs written by others, so everyone has to agree on one format.

**What does a browser really send?** A few lines of text. HTTP has its own answer to the question of where a message ends: an empty line ends the headers, and `Content-Length` tells how long the file is. That is why one connection can carry many requests.

The path in a request comes from a stranger, so the server checks that it still points inside the folder of the site.

| **One connection, several requests** |
|:---:|
| <img src="images/guide/http.gif" width="390" alt="Animation: a request, the file lookup, the response, and a second request on the same connection"> |

### File sync (project 4)

The web server only hands out files. Now clients change them too, from several computers. Two new questions come up: what has changed, and whose version counts? From here on, gRPC takes care of the messages, so the projects can focus on the data.

**How do you sync a file without sending all of it?** Name every block by the hash of its content. If the hash is the same, the content is the same, so there is nothing to send.

Blocks never change, because a new content gets a new name. Only one small record changes: the list of hashes that makes up the newest version. The client uploads the blocks first and the record last, so others never see half a file.

**Whose version counts?** Every change raises the version number by one. If two clients both create version 6, the server accepts the first and rejects the second.

| **Change one block, send one block** | **Two people edit at once** |
|:---:|:---:|
| <img src="images/guide/blocks-and-hashes.gif" width="390" alt="Animation: editing one block changes one hash, and only that block is uploaded"> | <img src="images/guide/version-conflict.gif" width="390" alt="Animation: two clients create version 6, the first one is accepted, and the second downloads that version"> |

### Many block servers (project 5)

In project 4, one server keeps the content of all files. Sooner or later it is full, and every upload has to wait for it. The blocks have to be spread over several servers.

**Which server keeps which block?** Everyone should be able to work it out alone, without asking a central list. Dividing the hash by the number of servers and using the remainder does that, until the number of servers changes. Then almost every block has a new home.

On a ring, the hash is a position, and a block belongs to the next server clockwise. A new server only takes over the blocks just before it.

**How does a hash become a position?** A SHA-256 hash is already a number. It only looks like random text because it is written in hexadecimal. The animation shows how far along the whole range it lies, from 0 to 99. The first two digits are enough for an estimate: `2c` is 44 out of 256, or about 17%.

| Hashed text | Hash starts with | Position | Kept by |
|---|---|:---:|---|
| Block `hello` | `2cf2` | 17 | Server 8082, the next one clockwise |
| Block `hello!` | `ce06` | 80 | Server 8082, after passing 99 |
| Server `blockstorelocalhost:8082` | `387c` | 22 | |
| Server `blockstorelocalhost:8081` | `ad3a` | 67 | |

One more character moves the block from 17 to 80, so blocks spread over the ring almost at random. The same text always gets the same position, so everyone finds the same server. The code skips the step to 0–99 and compares the full hashes directly.

| **Add a server, move little** |
|:---:|
| <img src="images/guide/consistent-hashing.gif" width="390" alt="Animation: each block goes clockwise to the next server, and adding server D moves 2 of 8 blocks instead of 7"> |

### RAFT (project 6)

Project 5 spreads the blocks over many servers, but a single metadata server still keeps the records: which version of a file is the newest, and which blocks it consists of.

**Why is one metadata server a problem?** If it fails, nobody can sync. If its records are lost, the blocks are still there, but nobody knows which blocks belong to which file. The smallest part of the system is the one that everything depends on.

**Why not simply keep three copies?** Copying is easy as long as everything works. The hard part is keeping the copies the same when servers fail and messages get lost. That is the problem RAFT solves:

| What can go wrong | What RAFT does |
|---|---|
| Two updates reach the servers in a different order, and the copies differ | One server is the leader. It puts all updates in one order, the log |
| A server confirms a write and fails before anyone else has it | The leader confirms a write only after a majority has stored it |
| A server was down and missed some updates | The leader sends it the missing entries |
| An old leader comes back and still gives orders | Every leader has a term number, and the higher one wins |
| After a failure, the logs end differently | The followers take over the log of the leader |

**Why is a log enough?** If all servers start the same and apply the same updates in the same order, they end up the same. So RAFT only has to keep one thing equal: the log.

**Why a majority?** Half is not enough, because two halves could decide different things. Two majorities always share a server, and that server remembers the write.

| **How a write becomes safe** | **Why a majority?** |
|:---:|:---:|
| <img src="images/guide/raft-write.gif" width="390" alt="Animation: the leader logs an update, copies it to a follower, commits it with 2 of 3 servers, and later brings the failed follower up to date"> | <img src="images/guide/raft-majority.gif" width="390" alt="Animation: two of five servers may fail, three may not, and any two majorities share a server"> |

**What happens in a write, and in a heartbeat?** There are two ways in: a client sends an update, or it is time for a heartbeat (pink). From there on, the process is the same. The left side shows the leader, the right side what every follower does on its own. White and green arrows are the normal path, red ones show what goes wrong, and yellow ones send the message again.

![Flowchart: the leader logs an update, or starts a heartbeat, and sends a message to the followers; each follower checks the term and the entry before, stores the update and replies; once a majority has stored it, the leader commits it and answers the client](images/guide/raft-write-flow.svg)

**What is inside a heartbeat?** The leader remembers for each follower where to continue, so the same heartbeat can carry different content for each of them. Every message has four parts:

| Part | What the follower does with it |
|---|---|
| Term | Rejects the message if the term is lower than its own |
| Number and term of the entry before | Checks that its own log matches there. If not, the leader steps back by one entry and tries again |
| New entries | Stores them. If nothing is missing, this part is empty |
| Committed up to | Knows that these entries count, and applies them |

If a follower is down, no answer comes back and the leader's note does not change. Once the follower is back, the next heartbeat continues at the first missing entry. Full RAFT sends heartbeats on a timer. In this project, they are sent when `SendHeartbeat` is called, and the same message also goes out with every read and write.

| **What is inside a heartbeat?** |
|:---:|
| <img src="images/guide/raft-heartbeat.gif" width="390" alt="Animation: the leader sends follower 1 an empty message and follower 2 the missing entry z, and both learn that z is committed"> |

**What happens after a failure?** An old leader notices the higher term and steps down. If the logs differ, the leader finds the last entry that both agree on, and replaces what follows. It never changes its own log.

| **The old leader returns** | **Repairing a log that differs** |
|:---:|:---:|
| <img src="images/guide/raft-terms.gif" width="390" alt="Animation: a leader that was cut off returns with an old term, is rejected, and becomes a follower"> | <img src="images/guide/raft-log-repair.gif" width="390" alt="Animation: the leader steps back until the terms match, then overwrites the entries that differ"> |

**What does it cost?** Every write has to wait for a majority. With three servers, one may fail. If two fail, writes stop until one is back, because waiting is better than confirming something that may be lost.

Full RAFT also elects a new leader by itself. This project does not include that part: `SetLeader` chooses the leader from outside.

The code for this part is in [`RaftSurfstoreServer.go`](Surfstore_final/pkg/surfstore/RaftSurfstoreServer.go) and [`RaftUtils.go`](Surfstore_final/pkg/surfstore/RaftUtils.go).

### All together

The finished file service combines projects 4, 5 and 6: blocks and versions, many block servers, and records that survive a failure.

**How are consistent hashing and RAFT related?** They are not. They answer different questions and happen to work in the same system: consistent hashing splits the data, and RAFT copies it.

| | Consistent hashing | RAFT |
|---|---|---|
| Question | Which server keeps this piece? | How do the copies stay the same? |
| Problem it solves | One server is too small | One server can fail |
| More servers mean | Room for more data | More failures survived, but no extra room |
| How it works | A formula that everyone can work out alone | Rules that keep the servers talking to each other |
| In SurfStore | The blocks, which are large | The records, which are small but vital |

![Diagram: consistent hashing gives every block server different blocks, RAFT gives every metadata server the same records, and many databases split the data first and then copy every part](images/guide/split-or-copy.svg)

A download uses both. The client asks the leader which blocks make up the newest version, and RAFT makes sure that the answer can be trusted. Then it asks where these blocks are, and consistent hashing gives the answer.

**Who talks to whom?** The metadata servers only keep the small records. The content goes straight between the client and the block servers. That way, large files never pass through the metadata servers.

![Diagram: the client asks the metadata servers for versions and block locations, and exchanges the blocks directly with the block servers](images/guide/surfstore-structure.svg)

**What happens in one sync?** The client compares versions, then uploads or downloads each file. The color of a box shows who is involved in that step.

![Flowchart: scan the folder, get the versions, then upload, download or do nothing for each file, and save the new versions](images/guide/surfstore-sync-flow.svg)

The diagrams show the final version. Project 4 has one metadata server and one block server, and project 5 adds more block servers.

### What real systems do

RAFT has not been replaced, and consistent hashing is still in use. What changes is how they are used. The basic versions from class have clear weak spots, and real systems keep the idea and fix those.

| | Good at | Weak spot of the basic version | What real systems do |
|---|---|---|---|
| **Consistent hashing** | Everyone can work out the owner alone, and little moves when a server joins | Uneven shares, and one neighbor takes over everything after a failure | Many positions per server ([Cassandra](https://apache.googlesource.com/cassandra/+/208a71c00841ae9e79a2f17496beb61d42486094/doc/modules/cassandra/pages/architecture/dynamo.adoc)), or fixed slots with a table ([Redis Cluster](https://redis.io/docs/latest/operate/oss_and_stack/management/scaling/)) |
| **RAFT** | Confirmed writes survive failures, and all copies agree | One leader handles every write, and surviving 2 failures takes 5 copies | Many small groups ([CockroachDB](https://www.cockroachlabs.com/docs/stable/architecture/replication-layer)), or RAFT only for small, important data ([etcd](https://etcd.io/docs/v3.7/faq/), [Kafka](https://kafka.apache.org/44/design/design/)) |

**How do you make the ring fair?** With one position per server, the shares are a matter of luck. With many positions, long and short pieces even out, and after a failure everyone takes a part of the work. The numbers in the animation come from real SHA-256 hashes.

**Can you do without the ring?** Taking the remainder failed because the number of servers changes. So take the remainder of a number that never changes: Redis Cluster always has 16384 slots, and a table says which server has which slot. The price is that everyone has to agree on that table.

| **Many positions per server** | **Fixed slots and a table** |
|:---:|:---:|
| <img src="images/guide/virtual-nodes.gif" width="390" alt="Animation: with one position each, server D goes from 31% to 73% when A fails; with 16 positions each, the other three share the work"> | <img src="images/guide/hash-slots.gif" width="390" alt="Animation: a hash gives one of 12 fixed slots, a table gives the server, and adding server D moves 3 of 12 slots"> |

**How do you get past the single leader?** Split the keys into ranges and run one RAFT group for each. The rules inside a group stay the same, but the leaders sit on different servers. The price: an operation across two ranges needs extra coordination.

**How do you avoid five copies?** Let RAFT keep only a short list of the servers that have all the data, and copy the data itself in a cheaper way. Kafka works like this with its in-sync replicas. The price: a write has to wait for every server on the list.

| **Many RAFT groups** | **RAFT only for the list** |
|:---:|:---:|
| <img src="images/guide/multi-raft.gif" width="390" alt="Animation: with three groups, three leaders on different servers take writes at once, and a failure stops only one range for a moment"> | <img src="images/guide/raft-for-the-list.gif" width="390" alt="Animation: five copies through RAFT survive two failures; three copies plus a small RAFT group that keeps the list also survive two"> |

SurfStore is already a first step towards the last idea: the small records go through RAFT, and the large blocks do not. What is missing is a second copy of each block.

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
