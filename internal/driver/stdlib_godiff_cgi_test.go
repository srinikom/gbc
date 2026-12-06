package driver_test

import "testing"

// TestStdDifferentialCGI: net/http/cgi (M75 T11) against Go:
// RequestFromMap over Go's child_test environments and bad ones, the
// child side (Serve answering the request in the program's own
// environment: header written, a sniffed Content-Type, a duplicate
// WriteHeader), and a Handler running /bin/sh scripts behind a
// loopback server (environment, body on stdin, Status, Location,
// internal redirect, missing headers and Content-Type).
func TestStdDifferentialCGI(t *testing.T) {
	goDiffRun(t, cgiProg)
}

const cgiProg = `package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
)

func show(env map[string]string) {
	r, err := cgi.RequestFromMap(env)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	keys := make([]string, 0, len(r.Header))
	for k := range r.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var hs []string
	for _, k := range keys {
		hs = append(hs, k+"="+strings.Join(r.Header[k], ","))
	}
	fmt.Printf("%s %s %s %d.%d host=%q remote=%q cl=%d close=%v trailer=%v ua=%q ref=%q a=%q [%s]\n",
		r.Method, r.URL, r.Proto, r.ProtoMajor, r.ProtoMinor, r.Host, r.RemoteAddr, r.ContentLength,
		r.Close, r.Trailer != nil, r.UserAgent(), r.Referer(), r.FormValue("a"), strings.Join(hs, " "))
}

func requests() {
	show(map[string]string{
		"SERVER_PROTOCOL": "HTTP/1.1",
		"REQUEST_METHOD":  "GET",
		"HTTP_HOST":       "example.com",
		"HTTP_REFERER":    "elsewhere",
		"HTTP_USER_AGENT": "goclient",
		"HTTP_FOO_BAR":    "baz",
		"REQUEST_URI":     "/path?a=b",
		"CONTENT_LENGTH":  "123",
		"CONTENT_TYPE":    "text/xml",
		"REMOTE_ADDR":     "5.6.7.8",
		"REMOTE_PORT":     "54321",
	})
	show(map[string]string{
		"SERVER_PROTOCOL": "HTTP/1.1",
		"REQUEST_METHOD":  "GET",
		"HTTP_HOST":       "example.com",
		"HTTP_REFERER":    "elsewhere",
		"REQUEST_URI":     "/path?a=b",
		"CONTENT_TYPE":    "text/xml",
		"HTTPS":           "1",
		"REMOTE_ADDR":     "5.6.7.8",
	})
	show(map[string]string{
		"SERVER_PROTOCOL": "HTTP/1.1",
		"HTTP_HOST":       "",
		"REQUEST_METHOD":  "GET",
		"REQUEST_URI":     "/path?a=b",
		"CONTENT_LENGTH":  "123",
	})
	show(map[string]string{
		"SERVER_PROTOCOL": "HTTP/1.1",
		"HTTP_HOST":       "",
		"REQUEST_METHOD":  "GET",
		"SCRIPT_NAME":     "/dir/scriptname",
		"PATH_INFO":       "/p1/p2",
		"QUERY_STRING":    "a=1&b=2",
		"CONTENT_LENGTH":  "123",
	})
	show(map[string]string{
		"SERVER_PROTOCOL": "INCLUDED",
		"REQUEST_METHOD":  "POST",
		"REQUEST_URI":     "/x",
		"REMOTE_ADDR":     "::1",
	})
	show(map[string]string{"SERVER_PROTOCOL": "HTTP/1.1"})
	show(map[string]string{"SERVER_PROTOCOL": "HTTP/x", "REQUEST_METHOD": "GET"})
	show(map[string]string{"SERVER_PROTOCOL": "HTTP/1.0", "REQUEST_METHOD": "GET", "CONTENT_LENGTH": "abc"})
	show(map[string]string{"SERVER_PROTOCOL": "HTTP/1.0", "REQUEST_METHOD": "GET", "REQUEST_URI": "%zz"})
}

func childHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Child", r.URL.Path)
	fmt.Fprintf(w, "<html>%s %s q=%s</html>", r.Method, r.URL.Path, r.URL.Query().Get("q"))
	w.WriteHeader(500) // too late: reported on stderr
}

func child() {
	os.Setenv("SERVER_PROTOCOL", "HTTP/1.1")
	os.Setenv("REQUEST_METHOD", "GET")
	os.Setenv("HTTP_HOST", "child.example")
	os.Setenv("REQUEST_URI", "/c/page?q=7")
	mux := http.NewServeMux()
	mux.HandleFunc("/c/", childHandler)
	fmt.Println("--- child output:")
	err := cgi.Serve(mux)
	fmt.Println()
	fmt.Println("--- child done:", err)
	os.Unsetenv("REQUEST_METHOD")
	fmt.Println("no environment:", cgi.Serve(http.NewServeMux()))
}

func local(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "local %s %s host=%q", r.Method, r.URL.String(), r.Host)
}

// get sends one request without following redirects.
func get(method, u, body string) {
	req, _ := http.NewRequest(method, u, strings.NewReader(body))
	req.Header.Set("X-Foo", "bar")
	if body != "" {
		req.Header.Set("Content-Type", "text/plain")
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		fmt.Println(err)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("%s %s -> %d ct=%q x=%q loc=%q body=%q\n", method, u[strings.LastIndex(u, "/cgi"):], resp.StatusCode,
		resp.Header.Get("Content-Type"), resp.Header.Get("X-Script"), resp.Header.Get("Location"), b)
}

const script = ` + "`" + `case "$PATH_INFO" in
/env*) printf 'Content-Type: text/plain\r\nX-Script: 1\r\n\r\n'
  echo "method=$REQUEST_METHOD path=$PATH_INFO query=$QUERY_STRING script=$SCRIPT_NAME uri=$REQUEST_URI"
  echo "ct=$CONTENT_TYPE cl=$CONTENT_LENGTH foo=$HTTP_X_FOO gw=$GATEWAY_INTERFACE proto=$SERVER_PROTOCOL sw=$SERVER_SOFTWARE extra=$EXTRA"
  echo "remote=$REMOTE_ADDR host127=$(case $HTTP_HOST in 127.0.0.1:*) echo yes;; esac) file=$SCRIPT_FILENAME arg=$1"
  cat ;;
/status) printf 'Status: 404 Gone\r\nContent-Type: text/plain\r\n\r\nmissing' ;;
/redirect) printf 'Location: http://example.com/x\r\n\r\n' ;;
/internal) printf 'Location: /local?from=cgi\r\n\r\n' ;;
/nohead) printf 'no blank line' ;;
/notype) printf 'X-Only: 1\r\n\r\nbody' ;;
/bogus) printf 'bogus line\r\nBad Name: 1\r\nContent-Type: text/plain\r\n\r\nok' ;;
esac
` + "`" + `

func host() {
	lmux := http.NewServeMux()
	lmux.HandleFunc("/local", local)
	h := &cgi.Handler{
		Path:                "/bin/sh",
		Root:                "/cgi",
		Args:                []string{"-c", script, "sh", "first"},
		Env:                 []string{"EXTRA=x", "GATEWAY_INTERFACE=CGI/1.1"},
		PathLocationHandler: lmux,
	}
	mux := http.NewServeMux()
	mux.Handle("/cgi/", h)
	ts := httptest.NewServer(mux)
	get("GET", ts.URL+"/cgi/env/a?x=1", "")
	get("POST", ts.URL+"/cgi/env", "posted body")
	for _, p := range []string{"status", "redirect", "internal", "nohead", "notype", "bogus"} {
		get("GET", ts.URL+"/cgi/"+p, "")
	}
	ts.Close()
}

func main() {
	requests()
	child()
	host()
}
`
