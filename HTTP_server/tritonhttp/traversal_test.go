package tritonhttp

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Requests must only reach files inside the doc root of a configured host.
func TestRequestsStayInsideDocRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "site")
	sibling := filepath.Join(base, "site-private")
	files := map[string]string{
		filepath.Join(root, "index.html"):  "home",
		filepath.Join(sibling, "file.txt"): "private",
		filepath.Join(base, "outside.txt"): "outside",
	}
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(base, "outside.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}

	s := &Server{VirtualHosts: map[string]string{"site": root}}
	tests := []struct {
		name, host, url string
		want            int
	}{
		{"file in doc root", "site", "/index.html", 200},
		{"doc root index", "site", "/", 200},
		{"dots that stay inside", "site", "/a/../index.html", 200},
		{"missing file", "site", "/missing.html", 404},
		{"parent folder", "site", "/../outside.txt", 404},
		{"sibling with the same prefix", "site", "/../site-private/file.txt", 404},
		{"link to a file outside", "site", "/link.txt", 404},
		{"unknown host with absolute path", "unknown", filepath.Join(base, "outside.txt"), 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			go s.HandleConnection(server)
			fmt.Fprintf(client, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", tt.url, tt.host)
			res, err := http.ReadResponse(bufio.NewReader(client), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tt.want {
				t.Errorf("got status %d, want %d", res.StatusCode, tt.want)
			}
		})
	}
}
