package driver_test

import "testing"

// TestStdDifferentialHTTPFiles: file serving from Go's fs.go (M99 T6,
// 0078 decision 5) on a loopback server: FileServer over a Dir (files,
// directories with and without index.html, their redirects, listings
// with names that need escaping), ranges (single, multiple, suffix,
// invalid, not overlapping, on an empty file), If-Modified-Since,
// If-Unmodified-Since, If-None-Match, If-Match, If-Range (ETag and
// date), HEAD, content types by extension and by sniffing, path
// traversal attempts, FileServerFS over os.DirFS, StripPrefix in front
// of FileServer, ServeFile, ServeFileFS, ServeContent over a
// strings.Reader and a bytes.Reader with the headers an error drops,
// and ParseTime's three formats.
func TestStdDifferentialHTTPFiles(t *testing.T) {
	goDiffRun(t, httpFilesProg)
}

const httpFilesProg = `
//go:debug httpmuxgo121=0
//go:debug httpservecontentkeepheaders=0
package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var modtime = time.Date(2024, time.March, 5, 10, 20, 30, 0, time.UTC)

// do sends raw request bytes and returns the response without Date,
// the multipart boundary replaced.
func do(addr, req string) string {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err.Error()
	}
	defer c.Close()
	c.Write([]byte(req))
	b, err := io.ReadAll(c)
	if err != nil {
		return err.Error()
	}
	s := string(b)
	if i := strings.Index(s, "boundary="); i >= 0 {
		j := strings.Index(s[i:], "\r\n")
		s = strings.ReplaceAll(s, s[i+len("boundary="):i+j], "BOUNDARY")
	}
	var out []string
	lines := strings.Split(s, "\r\n")
	for _, l := range lines {
		if !strings.HasPrefix(l, "Date: ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "|")
}

func get(addr, path string, hdrs ...string) {
	req := "GET " + path + " HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n"
	for _, h := range hdrs {
		req += h + "\r\n"
	}
	fmt.Printf("GET %s %v\n  %s\n", path, hdrs, do(addr, req+"\r\n"))
}

func head(addr, path string) {
	fmt.Printf("HEAD %s\n  %s\n", path, do(addr, "HEAD "+path+" HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n\r\n"))
}

func write(dir, name, data string) {
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		fmt.Println(err)
	}
	os.Chtimes(p, modtime, modtime)
}

func mkdir(dir, name string) {
	p := filepath.Join(dir, name)
	os.Mkdir(p, 0o755)
	os.Chtimes(p, modtime, modtime)
}

func content(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Etag", "\"v1\"")
	w.Header().Set("Cache-Control", "max-age=60")
	http.ServeContent(w, r, "data.txt", modtime, strings.NewReader("0123456789abcdef"))
}

func sniffed(w http.ResponseWriter, r *http.Request) {
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader([]byte("<html><body>hi</body></html>")))
}

func typed(w http.ResponseWriter, r *http.Request) {
	w.Header()["Content-Type"] = nil
	http.ServeContent(w, r, "x.html", modtime, strings.NewReader("no type"))
}

func main() {
	dir, err := os.MkdirTemp("", "httpfs")
	if err != nil {
		fmt.Println(err)
		return
	}
	root := dir
	defer os.RemoveAll(root)
	write(dir, "hello.txt", "hello, world\n")
	write(dir, "page.html", "<p>page</p>\n")
	write(dir, "style.css", "body{}\n")
	write(dir, "noext", "<!DOCTYPE html><title>t</title>")
	write(dir, "bin", "\x00\x01\x02binary data")
	write(dir, "empty.txt", "")
	write(dir, "a b?#.txt", "odd name")
	write(dir, "<x>&.txt", "html name")
	mkdir(dir, "plain")
	write(dir, "plain/z.txt", "z")
	write(dir, "plain/a.txt", "a")
	write(dir, "plain/a.b", "ab")
	mkdir(dir, "plain/a")
	mkdir(dir, "site")
	write(dir, "site/index.html", "<h1>index</h1>\n")
	write(dir, "site/other.txt", "other")
	for _, d := range []string{"plain/a", "plain", "site", "."} {
		os.Chtimes(filepath.Join(dir, d), modtime, modtime)
	}

	mux := http.NewServeMux()
	//gbc:clone
	mux.Handle("/", http.FileServer(http.Dir(dir)))
	//gbc:clone
	mux.Handle("/static/", http.StripPrefix("/static", http.FileServer(http.Dir(dir))))
	mux.Handle("/fs/", http.StripPrefix("/fs/", http.FileServerFS(os.DirFS(dir))))
	mux.HandleFunc("/content", content)
	mux.HandleFunc("/sniffed", sniffed)
	mux.HandleFunc("/typed", typed)
	hello := filepath.Join(dir, "hello.txt")
	plain := filepath.Join(dir, "plain")
	fsys := os.DirFS(dir)
	mux.HandleFunc("/servefile/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, hello)
	})
	mux.HandleFunc("/servedir", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, plain)
	})
	mux.HandleFunc("/servefs/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, fsys, "site/other.txt")
	})
	srv := &http.Server{Handler: mux}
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

	// files, content types, directories
	for _, p := range []string{"/hello.txt", "/page.html", "/style.css", "/noext", "/bin", "/empty.txt",
		"/a%20b%3F%23.txt", "/%3Cx%3E&.txt", "/missing", "/plain", "/plain/", "/plain/?q=1", "/plain?q=1",
		"/site/", "/site", "/site/index.html", "/site/index.html?x=y", "/hello.txt/", "/plain/a.txt/",
		"/", "//hello.txt", "/./hello.txt", "/plain/../hello.txt"} {
		get(addr, p)
	}
	// path traversal
	for _, p := range []string{"/../hello.txt", "/plain/../../etc/passwd", "/%2e%2e/hello.txt", "/..%2fhello.txt",
		"/static/../hello.txt", "/plain/..%5c..%5cetc", "/servefile/..", "/servefile/a/../b", "/servefile/x..y"} {
		get(addr, p)
	}
	// ranges
	for _, r := range []string{"bytes=0-4", "bytes=7-", "bytes=-6", "bytes=-100", "bytes=0-0,2-3,5-", "bytes=0-1,0-1",
		"bytes=100-", "bytes=a-b", "items=0-1", "bytes=5-2", "bytes= 1 - 2 ", "bytes=-0", "bytes=0-1,100-200", "bytes=,0-2,"} {
		get(addr, "/hello.txt", "Range: "+r)
	}
	get(addr, "/empty.txt", "Range: bytes=0-10")
	get(addr, "/empty.txt", "Range: bytes=-1")
	get(addr, "/content", "Range: bytes=0-1,4-5,30-40")
	get(addr, "/content", "Range: bytes=0-100,0-100")
	// conditional requests
	lm := modtime.Format(http.TimeFormat)
	older := modtime.Add(-time.Hour).Format(http.TimeFormat)
	newer := modtime.Add(time.Hour).Format(time.RFC850)
	get(addr, "/hello.txt", "If-Modified-Since: "+lm)
	get(addr, "/hello.txt", "If-Modified-Since: "+older)
	get(addr, "/hello.txt", "If-Modified-Since: "+newer)
	get(addr, "/hello.txt", "If-Modified-Since: garbage")
	get(addr, "/hello.txt", "If-Unmodified-Since: "+older)
	get(addr, "/hello.txt", "If-Unmodified-Since: "+lm)
	get(addr, "/plain/", "If-Modified-Since: "+lm)
	get(addr, "/content", "If-None-Match: \"v1\"")
	get(addr, "/content", "If-None-Match: W/\"v1\"")
	get(addr, "/content", "If-None-Match: \"v2\", \"v1\"")
	get(addr, "/content", "If-None-Match: \"v2\"")
	get(addr, "/content", "If-None-Match: *")
	get(addr, "/content", "If-Match: \"v2\"")
	get(addr, "/content", "If-Match: \"v1\"")
	get(addr, "/content", "If-Match: W/\"v1\"")
	get(addr, "/content", "If-Match: *")
	get(addr, "/content", "Range: bytes=2-5", "If-Range: \"v1\"")
	get(addr, "/content", "Range: bytes=2-5", "If-Range: \"v2\"")
	get(addr, "/content", "Range: bytes=2-5", "If-Range: "+lm)
	get(addr, "/content", "Range: bytes=2-5", "If-Range: "+older)
	get(addr, "/content", "Range: bytes=x")
	get(addr, "/content", "Range: bytes=99-")
	get(addr, "/content", "If-None-Match: \"v1\"", "If-Modified-Since: "+older)
	fmt.Println(do(addr, "POST /content HTTP/1.1\r\nHost: h\r\nConnection: close\r\nIf-None-Match: \"v1\"\r\nContent-Length: 0\r\n\r\n"))
	fmt.Println(do(addr, "POST /hello.txt HTTP/1.1\r\nHost: h\r\nConnection: close\r\nIf-Modified-Since: "+lm+"\r\nContent-Length: 0\r\n\r\n"))
	get(addr, "/sniffed")
	get(addr, "/sniffed", "If-Modified-Since: "+lm)
	get(addr, "/typed")
	// HEAD
	head(addr, "/hello.txt")
	head(addr, "/plain/")
	head(addr, "/content")
	// StripPrefix, FileServerFS, ServeFile, ServeFileFS
	for _, p := range []string{"/static/hello.txt", "/static/plain/", "/static/plain", "/static/site/", "/static/missing",
		"/fs/hello.txt", "/fs/", "/fs/plain/", "/fs/plain", "/fs/site/", "/fs/site/index.html", "/fs/missing", "/fs/hello.txt/",
		"/servefile/whatever", "/servedir", "/servefs/x"} {
		get(addr, p)
	}
	get(addr, "/fs/hello.txt", "Range: bytes=1-3")
	get(addr, "/fs/hello.txt", "If-Modified-Since: "+lm)
	// ParseTime
	for _, s := range []string{"Tue, 05 Mar 2024 10:20:30 GMT", "Tuesday, 05-Mar-24 10:20:30 GMT", "Tue Mar  5 10:20:30 2024", "Tue, 05 Mar 2024 10:20:30 UTC", "yesterday", ""} {
		tm, err := http.ParseTime(s)
		fmt.Printf("ParseTime(%q) = %v %v\n", s, tm.UTC().Format(time.RFC3339), err != nil)
	}
	srv.Close()
	wg.Wait()
}
`
