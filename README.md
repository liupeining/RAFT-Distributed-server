# RAFT Distributed Network System

Course projects in Go from UCSD CSE 224 (Graduate Networked Systems), spring 2024. They start with sorting a file on one machine and end with a Dropbox-like file service that keeps working when some of its servers fail.

| # | Project | What it adds |
|---|---|---|
| 1 | [Local sort](go_local_sort_practice) | Sort fixed-size binary records on one machine |
| 2 | [Distributed sort](distributed_sort) | Sort across several servers that exchange records over TCP |
| 3 | [TritonHTTP](HTTP_server) | A web server for a subset of HTTP/1.1 |
| 4 | [SurfStore, phase 1](Surfstore_phase1) | File sync with one metadata server and one block server |
| 5 | [SurfStore, phase 2](Surfstore_phase2) | Many block servers, chosen by consistent hashing |
| 6 | [SurfStore with RAFT](Surfstore_final) | Several metadata servers kept in agreement by RAFT log replication |

The course staff provided the starter code and project specifications. Each project was first a separate repository. All of them were later combined here: the starter code is the first commit of each project, and my own commits follow with their original dates.

## 1. Local sort

Reads a file of 100-byte records, each with a 10-byte key and a 90-byte value, and writes them in ascending key order.

## 2. Distributed sort

Each server starts with its own input file. Servers send every record to the server responsible for its key range, then sort what they receive. Together, the output files form one sorted dataset.

<img width="641" alt="Distributed sort: servers exchange records, then each sorts its own key range" src="https://github.com/user-attachments/assets/d215a070-7dd3-44da-8959-0e1ce4e58e6f">

## 3. TritonHTTP

Serves static files for `GET` requests. It supports several requests on one connection, timeouts, virtual hosts, and `200`, `400` and `404` responses.

<img width="471" alt="TritonHTTP server" src="https://github.com/user-attachments/assets/61ff7bc8-c6f6-478b-a56f-9923f856242a">

## 4 to 6. SurfStore

SurfStore splits each file into blocks. Block servers store the blocks, and metadata servers record which blocks make up each version of a file.

<img width="711" alt="SurfStore with several block servers and metadata servers" src="https://github.com/user-attachments/assets/98b778e7-8301-4e6c-84c5-86b6b94c1ae8">

The final version replicates the metadata with part of the RAFT protocol:

- **Log replication:** the leader sends each update to the followers and commits it only after a majority has it.
- **Consistency:** a follower whose log conflicts with the leader's replaces the conflicting entries.
- **Fault tolerance:** updates still succeed while a majority of the metadata servers is running.

**Leader election is not implemented.** A new leader is chosen from outside by calling `SetLeader`, as the project was designed. The servers do not detect a failed leader or vote for a new one.

<img width="750" alt="RAFT log replication between metadata servers" src="https://github.com/user-attachments/assets/b2f0d8dd-9dea-4554-b201-f962519c0575">

The main code is in [`RaftSurfstoreServer.go`](Surfstore_final/pkg/surfstore/RaftSurfstoreServer.go) and [`RaftUtils.go`](Surfstore_final/pkg/surfstore/RaftUtils.go).

## Run it

You need Go. Each project is its own module, so run commands inside its folder:

```sh
# Distributed sort: four servers on one machine
cd distributed_sort/src && ./run-demo.sh

# TritonHTTP on port 8080
cd HTTP_server && make tritonhttpd

# SurfStore with RAFT: build the programs and run the tests
cd Surfstore_final && make test
```
