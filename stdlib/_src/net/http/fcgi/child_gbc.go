//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fcgi

// GBC syntax (M75 T12): the connection loop, the response writer (an
// http.ResponseWriter's Write takes a shared receiver, so its state is
// behind a mutex), Serve and ProcessEnv.

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"sync"
)

// envVarsContextKey uniquely identifies a mapping of CGI
// environment variables to their values in a request context
type envVarsContextKey struct{}

// Serve accepts incoming FastCGI connections on the listener l, creating a new
// goroutine for each. The goroutine reads requests and then calls handler
// to reply to them.
// If handler is nil, [http.DefaultServeMux] is used.
// (GBC: l must not be nil; Serve returns once the connections it
// accepted are served.)
func Serve(l net.Listener, handler http.Handler) error {
	if l == nil {
		return errNoListener
	}
	ch := make(chan net.Conn, 1)
	var wg sync.WaitGroup
	for {
		rw, err := l.Accept()
		if err != nil {
			return err
		}
		ch <- rw
		wg.Go(func() {
			c := <-ch
			serveConn(&c, &handler)
			c.Close()
		})
	}
}

// readFull reads n bytes from c.
func readFull(c ref[net.Conn], n int) ([]byte, error) {
	p := make([]byte, n)
	got := 0
	for got < n {
		k, err := c.Read(mut(p[got:]))
		got += k
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

// serveConn reads c's records in order; a request's handler runs when
// its stdin stream ends.
func serveConn(c ref[net.Conn], handler ref[http.Handler]) {
	var ch child = child{requests: make(map[uint16]*request)}
	for {
		hb, err := readFull(c, 8)
		if err != nil {
			return
		}
		h := parseHeader(hb[:])
		if h.Version != 1 {
			return // fcgi: invalid header version
		}
		rec, err := readFull(c, int(h.ContentLength)+int(h.PaddingLength))
		if err != nil {
			return
		}
		out, req, err := ch.handleRecord(h, rec[:h.ContentLength])
		if len(out) > 0 {
			if _, werr := c.Write(out[:]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
		if req != nil {
			keep := req.keepConn
			serveRequest(c, handler, &*req)
			if !keep {
				return
			}
		}
	}
}

// serveRequest runs the handler on req and sends the response.
func serveRequest(c ref[net.Conn], handler ref[http.Handler], req ref[request]) {
	var w response = response{header: make(http.Header), st: mutex(responseState{})}
	var out []byte
	httpReq, err := cgi.RequestFromMap(&req.params)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		msg := []byte(err.Error())
		out = appendRecord(out, typeStderr, req.reqId, msg[:])
	} else {
		httpReq.Body = io.NopCloser(bytes.NewReader(req.body[:]))
		env := filterOutUsedEnvVars(&req.params)
		httpReq = httpReq.WithContext(context.WithValue(httpReq.Context(), envVarsContextKey{}, env))
		if *handler == nil {
			http.DefaultServeMux.ServeHTTP(mut(w), mut(*httpReq))
		} else {
			handler.ServeHTTP(mut(w), mut(*httpReq))
		}
	}
	w.Write([]byte{}[:]) // make sure a response is sent
	g := w.st.Lock()
	out = appendStream(out, typeStdout, req.reqId, g.out[:])
	out = appendEndRequest(out, req.reqId, 0, statusRequestComplete)
	c.Write(out[:])
}

// ProcessEnv returns FastCGI environment variables associated with the request r
// for which no effort was made to be included in the request itself - the data
// is hidden in the request's context. As an example, if REMOTE_USER is set for a
// request, it will not be found anywhere in r, but it will be included in
// ProcessEnv's response (via r's context).
func ProcessEnv(r ref[http.Request]) map[string]string {
	ctx := r.Context()
	v := ctx.Value(envVarsContextKey{})
	switch env := v.(type) {
	case map[string]string:
		return clone(*env)
	}
	return nil
}

// response implements http.ResponseWriter.
type response struct {
	header http.Header
	st     mutex[responseState]
}

type responseState struct {
	code           int
	wroteHeader    bool
	wroteCGIHeader bool
	out            []byte // the CGI header and the body
}

func (r mut[response]) Header() mut[http.Header] {
	return mut(r.header)
}

func (r ref[response]) Write(p view[byte]) (int, error) {
	g := r.st.Lock()
	if !g.wroteHeader {
		g.wroteHeader = true
		g.code = http.StatusOK
	}
	if !g.wroteCGIHeader {
		g.wroteCGIHeader = true
		g.out = append(g.out, cgiHeader(g.code, &r.header, p)...)
	}
	g.out = append(g.out, p...)
	return len(p), nil
}

func (r mut[response]) WriteHeader(code int) {
	g := r.st.Lock()
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	g.code = code
}

// Flush does nothing: the response is sent when the handler returns.
func (r ref[response]) Flush() {}
