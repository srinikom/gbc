//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package httptest

// GBC syntax (M75 T7, docs/design/0069-net-extras.md decision 6): the
// Server serves from a goroutine that owns an arc of the http.Server
// (Config) and a listener sharing the Server's (Listener); Go follows
// the connections' states through http.Server.ConnState, GBC through
// the connections its listener hands out, which record when a request
// arrives and when its response is written. No TLS.

import (
	"errors"
	"net"
	"net/http"
)

// A Server is an HTTP server listening on a system-chosen port on the
// local loopback interface, for use in end-to-end HTTP tests.
type Server struct {
	URL      string // base URL of form http://ipaddr:port with no trailing slash
	Listener net.Listener

	// EnableHTTP2 controls whether HTTP/2 is enabled
	// on the server. It must be set between calling
	// NewUnstartedServer and calling Server.StartTLS.
	// (GBC: no HTTP/2.)
	EnableHTTP2 bool

	// Config may be changed after calling NewUnstartedServer and
	// before Start or StartTLS. (GBC: it is shared with the serving
	// goroutine, so its fields are read-only.)
	Config arc[http.Server]

	st      arc[mutex[serverState]]
	ln      arc[net.Listener]
	done    chan bool
	started bool
	waited  bool
}

type serverState struct {
	closed bool
	next   int
	conns  []trackedEntry
	idle   chan bool // a connection went idle or closed
}

type trackedEntry struct {
	id     int
	c      arc[net.Conn]
	active bool // a request was read and its response not yet written
}

func newLocalListener() net.Listener {
	l, err := net.Listen(&"tcp", &"127.0.0.1:0")
	if err != nil {
		l2, err2 := net.Listen(&"tcp6", &"[::1]:0")
		if err2 != nil {
			panic("httptest: failed to listen on a port: " + err2.Error())
		}
		return l2
	}
	return l
}

// NewServer starts and returns a new [Server].
// The caller should call Close when finished, to shut it down.
func NewServer(handler http.Handler) *Server {
	ts := NewUnstartedServer(handler)
	ts.Start()
	return ts
}

// NewUnstartedServer returns a new [Server] but doesn't start it.
//
// After changing its configuration, the caller should call Start or
// StartTLS.
//
// The caller should call Close when finished, to shut it down.
func NewUnstartedServer(handler http.Handler) *Server {
	ln := arc(newLocalListener())
	return new(Server{
		Listener: new(sharedListener{l: clone(ln)}),
		Config:   arc(http.Server{Handler: handler}),
		st:       arc(mutex(serverState{idle: make(chan bool, 1)})),
		ln:       ln,
		done:     make(chan bool, 1),
	})
}

// Start starts a server from NewUnstartedServer.
func (s mut[Server]) Start() {
	if s.URL != "" {
		panic("Server already started")
	}
	s.URL = "http://" + s.ln.Addr().String()
	s.started = true
	cfg := clone(s.Config)
	l := trackingListener{l: clone(s.ln), st: clone(s.st)}
	done := clone(s.done)
	go func() {
		cfg.Serve(take(l))
		done <- true
	}()
}

// StartTLS starts TLS on a server from NewUnstartedServer.
// GBC has no TLS: it panics.
func (s mut[Server]) StartTLS() {
	panic("httptest: StartTLS: GBC has no TLS (docs/limitations.md)")
}

// NewTLSServer starts and returns a new [Server] using TLS.
// GBC has no TLS: it panics.
func NewTLSServer(handler http.Handler) *Server {
	panic("httptest: NewTLSServer: GBC has no TLS (docs/limitations.md)")
}

// Close shuts down the server and blocks until all outstanding
// requests on this server have completed.
func (s mut[Server]) Close() {
	{
		g := s.st.Lock()
		if g.closed {
			return
		}
		g.closed = true
		for i := range g.conns {
			if !g.conns[i].active {
				g.conns[i].c.Close()
			}
		}
	}
	if !s.started {
		s.ln.Close()
		return
	}
	// Wait for the active requests: their connections close when
	// their responses are written (trackedConn.Write).
	for {
		{
			g := s.st.Lock()
			n := 0
			for i := range g.conns {
				if g.conns[i].active {
					n++
				}
			}
			if n == 0 {
				break
			}
		}
		idle := clone(s.idleChan())
		<-idle
	}
	s.ln.Close()
	if !s.waited {
		s.waited = true
		<-s.done
	}
}

func (s ref[Server]) idleChan() chan bool {
	g := s.st.Lock()
	return clone(g.idle)
}

// CloseClientConnections closes any open HTTP connections to the test
// Server.
func (s ref[Server]) CloseClientConnections() {
	g := s.st.Lock()
	for i := range g.conns {
		g.conns[i].c.Close()
	}
}

// Client returns an HTTP client configured for making requests to the
// server. (GBC: a new client per call; Go returns the same one, whose
// transport sends example.com to the server.)
func (s ref[Server]) Client() *http.Client {
	return new(http.Client{})
}

// sharedListener is the Server's Listener: it shares the listener the
// serving goroutine accepts from.
type sharedListener struct {
	l arc[net.Listener]
}

func (l ref[sharedListener]) Accept() (net.Conn, error) { return l.l.Accept() }
func (l ref[sharedListener]) Close() error              { return l.l.Close() }
func (l ref[sharedListener]) Addr() net.Addr            { return l.l.Addr() }

// trackingListener is the listener http.Server.Serve accepts from:
// its connections record their state in the Server's.
type trackingListener struct {
	l  arc[net.Listener]
	st arc[mutex[serverState]]
}

func (l ref[trackingListener]) Accept() (net.Conn, error) {
	c, err := l.l.Accept()
	if err != nil {
		return nil, err
	}
	ac := arc(c)
	g := l.st.Lock()
	if g.closed {
		ac.Close()
		return nil, errors.New("httptest: server closed")
	}
	g.next++
	id := g.next
	g.conns = append(g.conns, trackedEntry{id: id, c: clone(ac)})
	return new(trackedConn{id: id, c: ac, st: clone(l.st)}), nil
}

func (l ref[trackingListener]) Close() error   { return l.l.Close() }
func (l ref[trackingListener]) Addr() net.Addr { return l.l.Addr() }

// trackedConn is a served connection: a read that returns bytes makes
// it active (a request), a write (the whole response: the server
// buffers it) makes it idle again, and an idle connection of a closed
// Server is closed, as Go's httptest does on StateIdle.
type trackedConn struct {
	id int
	c  arc[net.Conn]
	st arc[mutex[serverState]]
}

func (c ref[trackedConn]) Read(b mutview[byte]) (int, error) {
	n, err := c.c.Read(b)
	if n > 0 {
		g := c.st.Lock()
		for i := range g.conns {
			if g.conns[i].id == c.id {
				g.conns[i].active = true
			}
		}
	}
	return n, err
}

func (c ref[trackedConn]) Write(b view[byte]) (int, error) {
	n, err := c.c.Write(b)
	g := c.st.Lock()
	for i := range g.conns {
		if g.conns[i].id == c.id {
			g.conns[i].active = false
			if g.closed {
				g.conns[i].c.Close()
			}
		}
	}
	select {
	case g.idle <- true:
	default:
	}
	return n, err
}

func (c ref[trackedConn]) Close() error {
	err := c.c.Close()
	g := c.st.Lock()
	for i := range g.conns {
		if g.conns[i].id == c.id {
			g.conns = removeEntry(take(g.conns), i)
			break
		}
	}
	select {
	case g.idle <- true:
	default:
	}
	return err
}

func (c ref[trackedConn]) LocalAddr() net.Addr  { return c.c.LocalAddr() }
func (c ref[trackedConn]) RemoteAddr() net.Addr { return c.c.RemoteAddr() }

func removeEntry(s []trackedEntry, i int) []trackedEntry {
	out := make([]trackedEntry, 0, len(s)-1)
	for j := range s {
		if j != i {
			out = append(out, take(s[j]))
		}
	}
	return out
}
