// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file implements CGI from the perspective of a child
// process.

// Package cgi implements CGI (Common Gateway Interface) as specified
// in RFC 3875.
//
// Note that using CGI means starting a new process to handle each
// request, which is typically less efficient than using a
// long-running server. This package is intended primarily for
// compatibility with existing systems.
//
// GBC (M75 T11, docs/design/0069-net-extras.md decision 8): Go 1.26.2's
// child.go and host.go. Edits: the child's body is read from stdin
// into memory (CONTENT_LENGTH bytes); HTTPS only changes the URL's
// scheme (GBC's Request has no TLS field); Serve's response writer is
// GBC syntax (child_gbc.go) and writes to os.Stdout unbuffered; the
// host buffers the child's output (Cmd.Output) before it parses the
// header, has no Logger (log.Printf is used) and no Stderr (the
// child's stderr goes to the host's; Handler.Stderr is not provided),
// and sorts the HTTP_ variables; see docs/limitations.md.
package cgi

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Request returns the HTTP request as represented in the current
// environment. This assumes the current program is being run
// by a web server in a CGI environment.
// The returned Request's Body is populated, if applicable.
func Request() (*http.Request, error) {
	r, err := RequestFromMap(envMap(os.Environ()))
	if err != nil {
		return nil, err
	}
	if r.ContentLength > 0 {
		data := make([]byte, r.ContentLength)
		n := 0
		for n < len(data) {
			k, err := os.Stdin.Read(data[n:])
			n += k
			if err != nil {
				break
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(data[:n]))
	}
	return r, nil
}

func envMap(env []string) map[string]string {
	m := make(map[string]string)
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}

// RequestFromMap creates an [http.Request] from CGI variables.
// The returned Request's Body field is not populated.
//
//gbc:param params=ref
func RequestFromMap(params map[string]string) (*http.Request, error) {
	r := new(http.Request)
	r.Method = params["REQUEST_METHOD"] + ""
	if r.Method == "" {
		return nil, errors.New("cgi: no REQUEST_METHOD in environment")
	}

	r.Proto = params["SERVER_PROTOCOL"] + ""
	var ok bool
	if r.Proto == "INCLUDED" {
		// SSI (Server Side Include) use case
		// CGI Specification RFC 3875 - section 4.1.4
		r.ProtoMajor, r.ProtoMinor = 1, 0
	} else if r.ProtoMajor, r.ProtoMinor, ok = http.ParseHTTPVersion(r.Proto); !ok {
		return nil, errors.New("cgi: invalid SERVER_PROTOCOL version")
	}

	r.Close = true
	r.Trailer = http.Header{}
	r.Header = http.Header{}

	r.Host = params["HTTP_HOST"] + ""

	if lenstr := params["CONTENT_LENGTH"] + ""; lenstr != "" {
		clen, err := strconv.ParseInt(lenstr, 10, 64)
		if err != nil {
			return nil, errors.New("cgi: bad CONTENT_LENGTH in environment: " + lenstr)
		}
		r.ContentLength = clen
	}

	if ct := params["CONTENT_TYPE"] + ""; ct != "" {
		r.Header.Set("Content-Type", ct)
	}

	// Copy "HTTP_FOO_BAR" variables to "Foo-Bar" Headers
	// (GBC: in sorted order, so that repeated keys keep an order).
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k+"")
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "HTTP_HOST" {
			continue
		}
		if after, found := strings.CutPrefix(k, "HTTP_"); found {
			r.Header.Add(strings.ReplaceAll(after, "_", "-"), params[k]+"")
		}
	}

	uriStr := params["REQUEST_URI"] + ""
	if uriStr == "" {
		// Hand-crafted test cases don't set REQUEST_URI, use SCRIPT_NAME + PATH_INFO
		uriStr = params["SCRIPT_NAME"] + params["PATH_INFO"]
		s := params["QUERY_STRING"] + ""
		if s != "" {
			uriStr += "?" + s
		}
	}

	// There's apparently a de-facto standard for this.
	// https://web.archive.org/web/20170105004655/http://docstore.mik.ua/orelly/linux/cgi/ch03_02.htm#ch03-35636
	https := false
	if s := params["HTTPS"] + ""; s == "on" || s == "ON" || s == "1" {
		https = true // GBC: no TLS state in the Request
	}

	if r.Host != "" {
		// Hostname is provided, so we can reasonably construct a URL.
		rawurl := r.Host + uriStr
		if !https {
			rawurl = "http://" + rawurl
		} else {
			rawurl = "https://" + rawurl
		}
		url, err := url.Parse(rawurl)
		if err != nil {
			return nil, errors.New("cgi: failed to parse host and REQUEST_URI into a URL: " + rawurl)
		}
		r.URL = url
	}
	// Fallback logic if we don't have a Host header or the URL
	// failed to parse
	if r.URL == nil {
		url, err := url.Parse(uriStr)
		if err != nil {
			return nil, errors.New("cgi: failed to parse REQUEST_URI into a URL: " + uriStr)
		}
		r.URL = url
	}

	// Request.RemoteAddr has its port set by Go's standard http
	// server, so we do here too.
	remotePort, _ := strconv.Atoi(params["REMOTE_PORT"] + "") // zero if unset or invalid
	r.RemoteAddr = net.JoinHostPort(params["REMOTE_ADDR"]+"", strconv.Itoa(remotePort))

	return r, nil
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
