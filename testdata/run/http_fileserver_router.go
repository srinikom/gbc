// gocompat
package main

// julienschmidt/httprouter's ServeFiles shape (M99 T6,
// docs/design/0078-os-net-http-slog-coverage.md decision 5): a router
// whose "/src/*filepath" route rewrites r.URL.Path to the matched
// parameter and calls an http.FileServer over a FileSystem (an
// http.Dir), served on loopback to concurrent clients: files, a
// directory listing, an index.html, a redirect, a range, a 304, a 404.

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Param is a single URL parameter, a key and a value.
type Param struct {
	Key   string
	Value string
}

// Params is a Param-slice, as returned by the router.
type Params []Param

// ByName returns the value of the first Param whose key matches name.
func (ps Params) ByName(name string) string {
	for _, p := range ps {
		if p.Key == name {
			return p.Value
		}
	}
	return ""
}

// Router serves a FileSystem under a "/prefix/*filepath" path, as
// httprouter's ServeFiles does.
type Router struct {
	prefix     string
	fileServer http.Handler
}

// ServeFiles serves files from the given file system root. The path
// must end with "/*filepath"; files are then served from the local
// path /defined/root/dir/*filepath.
func ServeFiles(path string, root http.FileSystem) *Router {
	if len(path) < 10 || path[len(path)-10:] != "/*filepath" {
		panic("path must end with /*filepath in path '" + path + "'")
	}
	return &Router{prefix: path[:len(path)-9], fileServer: http.FileServer(root)}
}

func (rt *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" && req.Method != "HEAD" || !strings.HasPrefix(req.URL.Path, rt.prefix) {
		http.NotFound(w, req)
		return
	}
	ps := Params{{Key: "filepath", Value: req.URL.Path[len(rt.prefix)-1:]}}
	req.URL.Path = ps.ByName("filepath")
	rt.fileServer.ServeHTTP(w, req)
}

var modtime = time.Date(2023, time.July, 1, 12, 0, 0, 0, time.UTC)

func write(name, data string) {
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		panic(err)
	}
	os.Chtimes(name, modtime, modtime)
}

func fetch(addr, path string, hdr string) string {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err.Error()
	}
	defer c.Close()
	c.Write([]byte("GET " + path + " HTTP/1.1\r\nHost: h\r\nConnection: close\r\n" + hdr + "\r\n"))
	b, err := io.ReadAll(c)
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, l := range strings.Split(string(b), "\r\n") {
		if !strings.HasPrefix(l, "Date: ") {
			out = append(out, l)
		}
	}
	return path + " " + hdr + "=> " + strings.Join(out, "|")
}

func main() {
	dir, err := os.MkdirTemp("", "router")
	if err != nil {
		panic(err)
	}
	root := dir
	defer os.RemoveAll(root)
	write(filepath.Join(dir, "main.txt"), "package main\n")
	write(filepath.Join(dir, "README"), "read me\n")
	os.Mkdir(filepath.Join(dir, "docs"), 0o755)
	write(filepath.Join(dir, "docs", "index.html"), "<h1>docs</h1>\n")
	os.Mkdir(filepath.Join(dir, "pkg"), 0o755)
	write(filepath.Join(dir, "pkg", "a.txt"), "package a\n")
	write(filepath.Join(dir, "pkg", "b.txt"), "package b\n")
	os.Chtimes(filepath.Join(dir, "docs"), modtime, modtime)
	os.Chtimes(filepath.Join(dir, "pkg"), modtime, modtime)

	router := ServeFiles("/src/*filepath", http.Dir(dir))
	srv := &http.Server{Handler: router}
	ready := make(chan string)
	var wg sync.WaitGroup
	wg.Go(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fmt.Println(err)
			close(ready)
			return
		}
		ready <- ln.Addr().String()
		srv.Serve(ln)
	})
	addr := <-ready

	type req struct{ path, hdr string }
	reqs := []req{
		{"/src/main.txt", ""},
		{"/src/README", ""},
		{"/src/docs/", ""},
		{"/src/docs", ""},
		{"/src/pkg/", ""},
		{"/src/pkg/a.txt", "Range: bytes=0-6\r\n"},
		{"/src/pkg/b.txt", "If-Modified-Since: " + modtime.Format(http.TimeFormat) + "\r\n"},
		{"/src/missing", ""},
		{"/other", ""},
	}
	out := make(chan string, len(reqs))
	var cw sync.WaitGroup
	for _, r := range reqs {
		cw.Go(func() {
			out <- fetch(addr, r.path, r.hdr)
		})
	}
	cw.Wait()
	close(out)
	var results []string
	for r := range out {
		results = append(results, r)
	}
	sort.Strings(results)
	for _, r := range results {
		fmt.Println(r)
	}
	srv.Close()
	wg.Wait()
}
