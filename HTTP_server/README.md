# TritonHTTP

A web server that supports part of HTTP/1.1. It reads requests from a TCP connection itself and does not use the HTTP package of Go.

![Animation: a request, the file lookup, the response, and a second request on the same connection](../images/guide/http.gif)

- Serves files for `GET` requests
- Several requests on one connection, which closes after 5 seconds without a request or when the client sends `Connection: close`
- Several sites on one server, chosen by the `Host` header
- Never serves files outside the folder of the site

| Response | When |
|---|---|
| `200 OK` | The file exists |
| `400 Bad Request` | The request is malformed or not a `GET` |
| `404 Not Found` | The site or file does not exist, or the path leaves the folder |

## Run it

```bash
make tritonhttpd
```

Then ask for a page from another terminal:

```bash
curl -i -H "Host: website1" http://localhost:8080/
```

The sites are listed in [`virtual_hosts.yaml`](virtual_hosts.yaml), and their files are in `docroot_dirs`. Run the tests with `go test ./...`.

The code is in [`tritonhttp`](tritonhttp): `server.go` reads requests, and `response.go` finds files and writes responses.
