//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cgi

// GBC syntax (M75 T11): an http.ResponseWriter's Write takes a shared
// receiver (0050), so the response's state (header written, status)
// is kept behind a mutex; the CGI header and the body go to os.Stdout
// as they are written.

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
)

// Serve executes the provided [Handler] on the currently active CGI
// request, if any. If there's no current CGI environment
// an error is returned. The provided handler may be nil to use
// [http.DefaultServeMux].
func Serve(handler http.Handler) error {
	req, err := Request()
	if err != nil {
		return err
	}
	if req.Body == nil {
		req.Body = http.NoBody
	}
	var w response = response{header: make(http.Header), url: req.URL.String(), st: mutex(responseState{})}
	if handler == nil {
		http.DefaultServeMux.ServeHTTP(mut(w), mut(*req))
	} else {
		handler.ServeHTTP(mut(w), mut(*req))
	}
	w.Write([]byte{}[:]) // make sure a response is sent
	return nil
}

type response struct {
	url    string // the request's URL, for the duplicate WriteHeader message
	header http.Header
	st     mutex[responseState]
}

type responseState struct {
	code           int
	wroteHeader    bool
	wroteCGIHeader bool
}

func (r ref[response]) Flush() {}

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
		r.writeCGIHeader(mut(*g), p)
	}
	return os.Stdout.Write(p)
}

func (r mut[response]) WriteHeader(code int) {
	g := r.st.Lock()
	if g.wroteHeader {
		// Note: explicitly using Stderr, as Stdout is our HTTP output.
		msg := []byte(fmt.Sprintf("CGI attempted to write header twice on request for %s", r.url))
		os.Stderr.Write(msg[:])
		return
	}
	g.wroteHeader = true
	g.code = code
}

// writeCGIHeader finalizes the header sent to the client and writes it to the output.
// p is not written by writeHeader, but is the first chunk of the body
// that will be written. It is sniffed for a Content-Type if none is
// set explicitly.
func (r ref[response]) writeCGIHeader(g mut[responseState], p view[byte]) {
	if g.wroteCGIHeader {
		return
	}
	g.wroteCGIHeader = true
	b := []byte("Status: " + strconv.Itoa(g.code) + " " + http.StatusText(g.code) + "\r\n")
	h := r.header.Clone()
	if h == nil {
		h = make(http.Header)
	}
	if _, hasType := h["Content-Type"]; !hasType {
		ct := http.DetectContentType(p)
		h.Set(&"Content-Type", &ct)
	}
	b = appendHeader(b, &h)
	b = append(b, "\r\n"...)
	os.Stdout.Write(b[:])
}
