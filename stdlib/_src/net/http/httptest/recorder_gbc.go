//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package httptest

// GBC syntax (M75 T7, docs/design/0069-net-extras.md decision 6): an
// http.ResponseWriter's Write takes a shared receiver (0050), so what
// Go's Write and Flush change in the recorder's fields (the header
// snapshot, a sniffed Content-Type, Code 200 of the implicit
// WriteHeader, Flushed) is kept behind a mutex and copied into the
// fields by the next Header, WriteHeader or Result call.

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

// ResponseRecorder is an implementation of [http.ResponseWriter] that
// records its mutations for later inspection in tests.
type ResponseRecorder struct {
	// Code is the HTTP response code set by WriteHeader.
	//
	// Note that if a Handler never calls WriteHeader or Write,
	// this might end up being 0, rather than the implicit
	// http.StatusOK. To get the implicit value, use the Result
	// method.
	Code int

	// HeaderMap contains the headers explicitly set by the Handler.
	// It is an internal detail.
	//
	// Deprecated: HeaderMap exists for historical compatibility
	// and should not be used. To access the headers returned by a handler,
	// use the Response.Header map as returned by the Result method.
	HeaderMap http.Header

	// Body is the buffer to which the Handler's Write calls are sent.
	// If nil, the Writes are silently discarded.
	Body *bytes.Buffer

	// Flushed is whether the Handler called Flush.
	Flushed bool

	st mutex[recorderState]
}

// recorderState is what Write and Flush record through a shared
// receiver.
type recorderState struct {
	wroteHeader bool
	snapHeader  http.Header // snapshot of HeaderMap at first Write
	hasSnap     bool
	sniffed     string // Content-Type set by the first Write, for HeaderMap
	implicit200 bool   // Code becomes 200 (Go's WriteHeader(200) in Write)
	flushed     bool
}

// NewRecorder returns an initialized [ResponseRecorder].
func NewRecorder() *ResponseRecorder {
	return new(ResponseRecorder{
		HeaderMap: make(http.Header),
		Body:      new(bytes.Buffer),
		Code:      200,
	})
}

// sync copies what Write and Flush recorded into the fields.
func (rw mut[ResponseRecorder]) sync() {
	g := rw.st.Lock()
	if g.sniffed != "" {
		if rw.HeaderMap == nil {
			rw.HeaderMap = make(http.Header)
		}
		rw.HeaderMap.Set(&"Content-Type", &g.sniffed)
		g.sniffed = ""
	}
	if g.implicit200 {
		rw.Code = 200
		g.implicit200 = false
	}
	if g.flushed {
		rw.Flushed = true
	}
}

// Header implements http.ResponseWriter. It returns the response
// headers to mutate within a handler. To test the headers that were
// written after a handler completes, use the Result method and see
// the returned Response value's Header.
func (rw mut[ResponseRecorder]) Header() mut[http.Header] {
	rw.sync()
	if rw.HeaderMap == nil {
		rw.HeaderMap = make(http.Header)
	}
	return mut(rw.HeaderMap)
}

// writeHeader writes a header if it was not written yet and
// detects Content-Type if needed (Go's, under the lock).
//
// bytes or str are the beginning of the response body.
// We pass both to avoid unnecessarily generate garbage
// in rw.WriteString which was created for performance reasons.
// Non-nil bytes win.
func (rw ref[ResponseRecorder]) writeHeader(g mut[recorderState], b view[byte], sniff bool) {
	if g.wroteHeader {
		return
	}
	var m http.Header
	if rw.HeaderMap != nil {
		m = cloneHeader(&rw.HeaderMap)
	} else {
		m = make(http.Header)
	}
	_, hasType := m["Content-Type"]
	hasTE := m.Get(&"Transfer-Encoding") != ""
	if sniff && !hasType && !hasTE {
		n := len(b)
		if n > 512 {
			n = 512
		}
		ct := http.DetectContentType(b[:n])
		m.Set(&"Content-Type", &ct)
		g.sniffed = ct
	}
	g.wroteHeader = true
	g.snapHeader = m
	g.hasSnap = true
	g.implicit200 = true // Go calls WriteHeader(200)
}

// code is the status Write sees (Code, or 200 after an implicit
// WriteHeader).
func (rw ref[ResponseRecorder]) code(g ref[recorderState]) int {
	if g.implicit200 {
		return 200
	}
	return rw.Code
}

// Write implements http.ResponseWriter. The data in buf is written to
// rw.Body, if not nil.
func (rw ref[ResponseRecorder]) Write(buf view[byte]) (int, error) {
	g := rw.st.Lock()
	rw.writeHeader(mut(*g), buf, true)
	if rw.Body != nil {
		rw.Body.Write(buf)
	}
	if !bodyAllowedForStatus(rw.code(&*g)) {
		return 0, http.ErrBodyNotAllowed
	}
	return len(buf), nil
}

// WriteString implements [io.StringWriter]. The data in str is written
// to rw.Body, if not nil.
func (rw ref[ResponseRecorder]) WriteString(str string) (int, error) {
	g := rw.st.Lock()
	rw.writeHeader(mut(*g), []byte(str)[:], true)
	if rw.Body != nil {
		rw.Body.WriteString(&str)
	}
	if !bodyAllowedForStatus(rw.code(&*g)) {
		return 0, http.ErrBodyNotAllowed
	}
	return len(str), nil
}

// WriteHeader implements [http.ResponseWriter].
func (rw mut[ResponseRecorder]) WriteHeader(code int) {
	rw.sync()
	{
		g := rw.st.Lock()
		if g.wroteHeader {
			return
		}
	}
	checkWriteHeaderCode(code)
	rw.Code = code
	if rw.HeaderMap == nil {
		rw.HeaderMap = make(http.Header)
	}
	g := rw.st.Lock()
	g.wroteHeader = true
	g.snapHeader = cloneHeader(&rw.HeaderMap)
	g.hasSnap = true
}

// Flush implements [http.Flusher]. To test whether Flush was
// called, see rw.Flushed (GBC: after the next Header, WriteHeader or
// Result call).
func (rw ref[ResponseRecorder]) Flush() {
	g := rw.st.Lock()
	rw.writeHeader(mut(*g), []byte{}[:], false) // Go: WriteHeader(200)
	g.flushed = true
}

// Result returns the response generated by the handler.
//
// The returned Response will have at least its StatusCode,
// Header, Body, and optionally Trailer populated.
// More fields may be populated in the future, so callers should
// not DeepEqual the result in tests.
//
// The Response.Header is a snapshot of the headers at the time of the
// first write call, or at the time of this call, if the handler never
// did a write.
//
// The Response.Body is guaranteed to be non-nil and Body.Read call is
// guaranteed to not return any error other than [io.EOF].
//
// Result must only be called after the handler has finished running.
// (GBC: each call returns a new Response; Go returns the same one.)
func (rw mut[ResponseRecorder]) Result() *http.Response {
	rw.sync()
	var snap http.Header
	{
		g := rw.st.Lock()
		if !g.hasSnap {
			if rw.HeaderMap != nil {
				g.snapHeader = cloneHeader(&rw.HeaderMap)
			} else {
				g.snapHeader = make(http.Header)
			}
			g.hasSnap = true
		}
		snap = cloneHeader(&g.snapHeader)
	}
	code := rw.Code
	if code == 0 {
		code = 200
	}
	res := new(http.Response{
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		StatusCode: code,
		Status:     fmt.Sprintf("%03d %s", code, http.StatusText(code)),
	})
	cl := snap.Get(&"Content-Length")
	res.ContentLength = parseContentLength(cl)
	if rw.HeaderMap != nil {
		res.Trailer = resultTrailer(&snap, &rw.HeaderMap)
	} else {
		empty := make(http.Header)
		res.Trailer = resultTrailer(&snap, &empty)
	}
	res.Header = snap
	if rw.Body != nil {
		res.Body = io.NopCloser(bytes.NewReader(rw.Body.Bytes()[:]))
	} else {
		res.Body = http.NoBody
	}
	return res
}

// cloneHeader is Header.Clone, never nil (GBC's Clone returns nil
// for an empty header; Go's only for a nil one).
func cloneHeader(h ref[http.Header]) http.Header {
	c := h.Clone()
	if c == nil {
		c = make(http.Header)
	}
	return c
}
