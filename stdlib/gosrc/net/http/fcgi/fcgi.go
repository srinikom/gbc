// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fcgi implements the FastCGI protocol.
//
// See https://fast-cgi.github.io/ for an unofficial mirror of the
// original documentation.
//
// Currently only the responder role is supported.
//
// GBC (M75 T12, docs/design/0069-net-extras.md decision 8): Go 1.26.2's
// fcgi.go and child.go. Edits: records are read and written as bytes
// (no encoding/binary struct I/O); each connection is served by one
// goroutine that reads its records in order and runs a request's
// handler when the request's stdin is complete (Go starts the handler
// at the first stdin record and streams the body through a pipe), so
// one handler runs at a time per connection; handleRecord returns the
// records to send and the completed request (moved out of the map);
// the GetValues pairs are written sorted; the response's output is
// sent when the handler returns (Flush does not send it early); Serve
// needs a listener (Go's nil uses standard input); the connection, the
// response writer, Serve and ProcessEnv are GBC syntax (child_gbc.go);
// see docs/limitations.md.
package fcgi

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// recType is a record type, as defined by
// https://web.archive.org/web/20150420080736/http://www.fastcgi.com/drupal/node/6?q=node/22#S8
type recType uint8

const (
	typeBeginRequest    recType = 1
	typeAbortRequest    recType = 2
	typeEndRequest      recType = 3
	typeParams          recType = 4
	typeStdin           recType = 5
	typeStdout          recType = 6
	typeStderr          recType = 7
	typeData            recType = 8
	typeGetValues       recType = 9
	typeGetValuesResult recType = 10
	typeUnknownType     recType = 11
)

// keep the connection between web-server and responder open after request
const flagKeepConn = 1

const (
	maxWrite = 65535 // maximum record body
	maxPad   = 255
)

const (
	roleResponder = iota + 1 // only Responders are implemented.
	roleAuthorizer
	roleFilter
)

const (
	statusRequestComplete = iota
	statusCantMultiplex
	statusOverloaded
	statusUnknownRole
)

type header struct {
	Version       uint8
	Type          recType
	Id            uint16
	ContentLength uint16
	PaddingLength uint8
	Reserved      uint8
}

// parseHeader decodes a record header (8 bytes).
//
//gbc:param b=view
func parseHeader(b []byte) header {
	return header{
		Version:       b[0],
		Type:          recType(b[1]),
		Id:            uint16(b[2])<<8 | uint16(b[3]),
		ContentLength: uint16(b[4])<<8 | uint16(b[5]),
		PaddingLength: b[6],
		Reserved:      b[7],
	}
}

// beginRequest's role and flags (content of a typeBeginRequest record).
//
//gbc:param content=view
func readBeginRequest(content []byte) (role uint16, flags uint8, err error) {
	if len(content) != 8 {
		return 0, 0, errors.New("fcgi: invalid begin request record")
	}
	return uint16(content[0])<<8 | uint16(content[1]), content[2], nil
}

// appendRecord appends a record with its padding (Go's writeRecord).
//
//gbc:param b=view
func appendRecord(dst []byte, recType recType, reqId uint16, b []byte) []byte {
	contentLength := len(b)
	paddingLength := uint8(-contentLength & 7)
	dst = append(dst, 1, byte(recType), byte(reqId>>8), byte(reqId), byte(contentLength>>8), byte(contentLength), paddingLength, 0)
	dst = append(dst, b...)
	for i := uint8(0); i < paddingLength; i++ {
		dst = append(dst, 0)
	}
	return dst
}

// appendStream appends data as records of at most maxWrite bytes
// followed by the empty record that ends the stream (Go's bufWriter
// over a streamWriter, flushed and closed).
//
//gbc:param data=view
func appendStream(dst []byte, recType recType, reqId uint16, data []byte) []byte {
	for len(data) > 0 {
		n := len(data)
		if n > maxWrite {
			n = maxWrite
		}
		dst = appendRecord(dst, recType, reqId, data[:n])
		data = data[n:]
	}
	return appendRecord(dst, recType, reqId, nil)
}

func appendEndRequest(dst []byte, reqId uint16, appStatus int, protocolStatus uint8) []byte {
	b := make([]byte, 8)
	b[0], b[1], b[2], b[3] = byte(appStatus>>24), byte(appStatus>>16), byte(appStatus>>8), byte(appStatus)
	b[4] = protocolStatus
	return appendRecord(dst, typeEndRequest, reqId, b)
}

// appendPairs appends name-value pairs as a stream (keys sorted; Go
// writes them in map order).
//
//gbc:param pairs=ref
func appendPairs(dst []byte, recType recType, reqId uint16, pairs map[string]string) []byte {
	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k+"")
	}
	sort.Strings(keys)
	var b []byte
	for _, k := range keys {
		v := pairs[k] + ""
		b = appendSize(b, uint32(len(k)))
		b = appendSize(b, uint32(len(v)))
		b = append(b, k...)
		b = append(b, v...)
	}
	return appendStream(dst, recType, reqId, b)
}

//gbc:param s=view
func readSize(s []byte) (uint32, int) {
	if len(s) == 0 {
		return 0, 0
	}
	size, n := uint32(s[0]), 1
	if size&(1<<7) != 0 {
		if len(s) < 4 {
			return 0, 0
		}
		n = 4
		size = uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
		size &^= 1 << 31
	}
	return size, n
}

//gbc:param s=view
func readString(s []byte, size uint32) string {
	if size > uint32(len(s)) {
		return ""
	}
	return string(s[:size])
}

// appendSize is Go's encodeSize.
func appendSize(b []byte, size uint32) []byte {
	if size > 127 {
		size |= 1 << 31
		return append(b, byte(size>>24), byte(size>>16), byte(size>>8), byte(size))
	}
	return append(b, byte(size))
}

// parseParams decodes a request's name-value pairs.
//
//gbc:param text=view
func parseParams(text []byte) map[string]string {
	params := map[string]string{}
	for len(text) > 0 {
		keyLen, n := readSize(text)
		if n == 0 {
			return params
		}
		text = text[n:]
		valLen, n := readSize(text)
		if n == 0 {
			return params
		}
		text = text[n:]
		if int(keyLen)+int(valLen) > len(text) {
			return params
		}
		key := readString(text, keyLen)
		text = text[keyLen:]
		val := readString(text, valLen)
		text = text[valLen:]
		params[key] = val
	}
	return params
}

// request holds the state for an in-progress request. As soon as it's
// complete (its stdin stream ended), it's handed to the handler.
type request struct {
	reqId     uint16
	params    map[string]string
	rawParams []byte
	body      []byte
	keepConn  bool
}

func newRequest(reqId uint16, flags uint8) *request {
	return &request{
		reqId:    reqId,
		params:   map[string]string{},
		keepConn: flags&flagKeepConn != 0,
	}
}

// child holds the requests of one connection (keyed by request ID).
type child struct {
	requests map[uint16]*request
}

var errCloseConn = errors.New("fcgi: connection should be closed")

var errNoListener = errors.New("fcgi: Serve needs a listener (GBC cannot serve standard input)")

// handleRecord handles one record: it returns the records to send
// back, the request whose stdin the record completed (nil if none) and
// an error that ends the connection.
//
//gbc:recv mut
//gbc:param content=view
func (c *child) handleRecord(h header, content []byte) ([]byte, *request, error) {
	_, ok := c.requests[h.Id]
	if !ok && h.Type != typeBeginRequest && h.Type != typeGetValues {
		// The spec says to ignore unknown request IDs.
		return nil, nil, nil
	}

	switch h.Type {
	case typeBeginRequest:
		if ok {
			// The server is trying to begin a request with the same ID
			// as an in-progress request. This is an error.
			return nil, nil, errors.New("fcgi: received ID that is already in-flight")
		}
		role, flags, err := readBeginRequest(content)
		if err != nil {
			return nil, nil, err
		}
		if role != roleResponder {
			return appendEndRequest(nil, h.Id, 0, statusUnknownRole), nil, nil
		}
		c.requests[h.Id] = newRequest(h.Id, flags)
		return nil, nil, nil
	case typeParams:
		req := c.requests[h.Id]
		// NOTE(eds): Technically a key-value pair can straddle the boundary
		// between two packets. We buffer until we've received all parameters.
		if len(content) > 0 {
			req.rawParams = append(req.rawParams, content...)
			return nil, nil, nil
		}
		req.params = parseParams(req.rawParams)
		req.rawParams = nil
		return nil, nil, nil
	case typeStdin:
		if len(content) > 0 {
			req := c.requests[h.Id]
			req.body = append(req.body, content...)
			return nil, nil, nil
		}
		//gbc:take
		req := c.requests[h.Id]
		delete(c.requests, h.Id)
		return nil, req, nil
	case typeGetValues:
		values := map[string]string{"FCGI_MPXS_CONNS": "1"}
		return appendPairs(nil, typeGetValuesResult, 0, values), nil, nil
	case typeData:
		// If the filter role is implemented, read the data stream here.
		return nil, nil, nil
	case typeAbortRequest:
		keep := c.requests[h.Id].keepConn
		delete(c.requests, h.Id)
		out := appendEndRequest(nil, h.Id, 0, statusRequestComplete)
		if !keep {
			// connection will close upon return
			return out, nil, errCloseConn
		}
		return out, nil, nil
	default:
		b := make([]byte, 8)
		b[0] = byte(h.Type)
		return appendRecord(nil, typeUnknownType, 0, b), nil, nil
	}
}

// ErrRequestAborted is returned by Read when a handler attempts to read the
// body of a request that has been aborted by the web server. (GBC: a
// handler runs only once its body is complete, so it never sees it.)
var ErrRequestAborted = errors.New("fcgi: request aborted by web server")

// ErrConnClosed is returned by Read when a handler attempts to read the body of
// a request after the connection to the web server has been closed. (GBC:
// never returned; see ErrRequestAborted.)
var ErrConnClosed = errors.New("fcgi: connection to web server closed")

//gbc:param envVars=ref
func filterOutUsedEnvVars(envVars map[string]string) map[string]string {
	withoutUsedEnvVars := make(map[string]string)
	for k, v := range envVars {
		if addFastCGIEnvToContext(k) {
			withoutUsedEnvVars[k+""] = v + ""
		}
	}
	return withoutUsedEnvVars
}

// addFastCGIEnvToContext reports whether to include the FastCGI environment variable s
// in the http.Request.Context, accessible via ProcessEnv.
func addFastCGIEnvToContext(s string) bool {
	// Exclude things supported by net/http natively:
	switch s {
	case "CONTENT_LENGTH", "CONTENT_TYPE", "HTTPS",
		"PATH_INFO", "QUERY_STRING", "REMOTE_ADDR",
		"REMOTE_HOST", "REMOTE_PORT", "REQUEST_METHOD",
		"REQUEST_URI", "SCRIPT_NAME", "SERVER_PROTOCOL":
		return false
	}
	if strings.HasPrefix(s, "HTTP_") {
		return false
	}
	// Explicitly include FastCGI-specific things.
	// This list is redundant with the default "return true" below.
	// Consider this documentation of the sorts of things we expect
	// to maybe see.
	switch s {
	case "REMOTE_USER":
		return true
	}
	// Unknown, so include it to be safe.
	return true
}

// cgiHeader is the CGI header Go's response writes before the first
// body bytes: the status line, the header (a sniffed Content-Type when
// none is set) and a blank line.
//
//gbc:param h=ref p=view
func cgiHeader(code int, h http.Header, p []byte) []byte {
	b := []byte("Status: " + strconv.Itoa(code) + " " + http.StatusText(code) + "\r\n")
	hh := http.Header{}
	for k, vs := range h {
		hh[k+""] = append([]string(nil), vs...)
	}
	// Go's WriteHeader edits the handler's header; GBC edits the copy.
	if code == http.StatusNotModified {
		// Must not have body.
		hh.Del("Content-Type")
		hh.Del("Content-Length")
		hh.Del("Transfer-Encoding")
	}
	if hh.Get("Date") == "" {
		hh.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	}
	if _, hasType := hh["Content-Type"]; code != http.StatusNotModified && !hasType {
		hh.Set("Content-Type", http.DetectContentType(p))
	}
	b = appendHeader(b, hh)
	return append(b, "\r\n"...)
}

// appendHeader is Header.Write: the keys sorted, each value with
// newlines replaced by spaces and surrounding white space trimmed.
//
//gbc:param h=ref
func appendHeader(b []byte, h http.Header) []byte {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k+"")
	}
	sort.Strings(keys)
	for _, k := range keys {
		for i := 0; i < len(h[k]); i++ {
			v := h[k][i] + ""
			v = strings.ReplaceAll(v, "\r", " ")
			v = strings.ReplaceAll(v, "\n", " ")
			v = strings.Trim(v, " \t")
			b = append(b, k...)
			b = append(b, ": "...)
			b = append(b, v...)
			b = append(b, "\r\n"...)
		}
	}
	return b
}
