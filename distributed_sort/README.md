# Distributed sort

Sorts records that are spread over several servers. The records have the same format as in the [local sort](../go_local_sort_practice).

![Animation: records are sent to the server that owns their key range and sorted there](../images/guide/distributed-sort.gif)

The animation uses short keys, the numbers 0 to 15. The real keys have 10 bytes, but the rule is the same: with four servers, the first two bits are the number of the owner.

1. Every server connects to all the others over TCP.
2. It reads its input file and looks at the first bits of each key. They give the number of the server that owns the record.
3. It keeps its own records and sends the others to their owner. A final message tells each server that nothing more will come.
4. Once all other servers have finished, it sorts its records and writes them to its output file.

Every message has 101 bytes: 1 byte that marks a record (0) or the end (1), and the 100-byte record.

The number of servers has to be a power of two. If many keys start with the same bits, one server does most of the work.

## Run it

```bash
cd src
./run-demo.sh
```

This starts four servers on one computer with the files in `testcases/testcase1`. The code is in [`netsort.go`](src/netsort.go).
