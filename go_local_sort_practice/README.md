# Local sort

Sorts a file of 100-byte records in ascending key order. Each record has a 10-byte key and a 90-byte value, both binary. The whole file is read into memory, so it has to fit there.

The code is in [`src/sort.go`](src/sort.go).

## Run it

The course provides small tools in `utils/`. Choose the folder for your system: `mac-arm64`, `mac-intel`, `linux-amd64` or `windows-x86`.

```bash
go build -o bin/sort src/sort.go
utils/mac-arm64/bin/gensort input.dat "1 mb"
bin/sort input.dat output.dat
utils/mac-arm64/bin/valsort output.dat
```

| Tool | What it does |
|---|---|
| `gensort` | Creates a file with random records |
| `showsort` | Prints the records as text |
| `valsort` | Checks whether a file is sorted |
