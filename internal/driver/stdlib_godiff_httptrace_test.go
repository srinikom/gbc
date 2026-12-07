package driver_test

import "testing"

// TestStdDifferentialHTTPTrace: net/http/httptrace (M75 T10) against
// Go: the hooks GBC's client calls (GetConn, ConnectStart, ConnectDone,
// GotConn, WroteHeaders, WroteRequest, GotFirstResponseByte) fire in
// Go's order for loopback requests (DNS and TLS hooks are not set), a
// dead server's ConnectDone error, two traces composed (the newer
// hook first), hooks set after the struct is built, and concurrent
// requests each with its own trace. Requests set Close so that Go's
// transport opens a connection per request, as GBC's does.
func TestStdDifferentialHTTPTrace(t *testing.T) {
	goDiffRun(t, httptraceProg)
}

const httptraceProg = `package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
)

// loop names a loopback host:port without its port.
func loop(s string) string {
	if strings.HasPrefix(s, "127.0.0.1:") {
		return "127.0.0.1:PORT"
	}
	return s
}

// full sets every hook GBC's client calls. (Each hook captures nothing:
// GBC's translator cannot yet share one captured string between several
// stored closures.)
func full() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn: func(hostPort string) {
			fmt.Println("GetConn", loop(hostPort))
		},
		ConnectStart: func(network, addr string) {
			fmt.Println("ConnectStart", network, loop(addr))
		},
		ConnectDone: func(network, addr string, err error) {
			fmt.Println("ConnectDone", network, loop(addr), err != nil)
		},
		GotConn: func(info httptrace.GotConnInfo) {
			fmt.Println("GotConn reused", info.Reused, "idle", info.WasIdle, info.IdleTime,
				"remote", loop(info.Conn.RemoteAddr().String()), info.Conn.LocalAddr().Network())
		},
		WroteHeaders: func() {
			fmt.Println("WroteHeaders")
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			fmt.Println("WroteRequest", info.Err)
		},
		GotFirstResponseByte: func() {
			fmt.Println("GotFirstResponseByte")
		},
	}
}

func do(ctx context.Context, u string) {
	r0, _ := http.NewRequest("GET", u, nil)
	req := r0.WithContext(ctx)
	req.Close = true
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("error:", err != nil)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Println(resp.StatusCode, string(b))
}

// firstBytes counts the first response bytes of concurrent requests.
var firstBytes atomic.Int64

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "hello ", r.URL.Path)
	})
	srv := httptest.NewServer(mux)
	do(httptrace.WithClientTrace(context.Background(), full()), srv.URL+"/a")

	older := &httptrace.ClientTrace{
		GetConn: func(hostPort string) {
			fmt.Println("older GetConn", loop(hostPort))
		},
		GotFirstResponseByte: func() {
			fmt.Println("older GotFirstResponseByte")
		},
	}
	newer := &httptrace.ClientTrace{}
	newer.GetConn = func(hostPort string) {
		fmt.Println("newer GetConn", loop(hostPort))
	}
	newer.WroteHeaders = func() {
		fmt.Println("newer WroteHeaders")
	}
	fmt.Println("set:", newer.GetConn != nil, newer.GotConn != nil)
	ctx := httptrace.WithClientTrace(context.Background(), older)
	ctx = httptrace.WithClientTrace(ctx, newer)
	do(ctx, srv.URL+"/b")

	do(context.Background(), srv.URL+"/untraced")

	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL + ""
	dead.Close()
	do(httptrace.WithClientTrace(context.Background(), full()), deadURL+"/x")

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			tr := &httptrace.ClientTrace{
				GotFirstResponseByte: func() {
					firstBytes.Add(1)
				},
			}
			r0, _ := http.NewRequest("GET", u, nil)
			req := r0.WithContext(httptrace.WithClientTrace(context.Background(), tr))
			req.Close = true
			resp, err := http.DefaultClient.Do(req)
			if err == nil {
				io.ReadAll(resp.Body)
				resp.Body.Close()
			}
		}(fmt.Sprintf("%s/c%d", srv.URL, i))
	}
	wg.Wait()
	fmt.Println("concurrent first bytes:", firstBytes.Load())
	srv.Close()
}
`
