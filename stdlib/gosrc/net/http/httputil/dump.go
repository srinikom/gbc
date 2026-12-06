// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package httputil

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

// isNoBody reports whether b is http.NoBody (GBC compares interface
// values only with nil).
//
//gbc:param b=ref
func isNoBody(b io.ReadCloser) bool {
	return fmt.Sprintf("%T", b) == "http.noBody"
}

// slurp reads all of b into memory and closes it (Go's drainBody; the
// callers replace the body with a reader of the same bytes). A nil body
// and http.NoBody are not read.
//
//gbc:param b=mut
func slurp(b io.ReadCloser) ([]byte, error) {
	if b == nil || isNoBody(b) {
		return nil, nil
	}
	data, err := io.ReadAll(b)
	if err != nil {
		return nil, err
	}
	if err = b.Close(); err != nil {
		return nil, err
	}
	return data, nil
}

// refill gives b the bytes slurp read, unless it is nil or http.NoBody.
//
//gbc:param r=mut
func refill(r *http.Request, data []byte) {
	if r.Body != nil && !isNoBody(r.Body) {
		r.Body = io.NopCloser(bytes.NewReader(data))
	}
}

// DumpRequestOut is like [DumpRequest] but for outgoing client requests. It
// includes any headers that the standard [http.Transport] adds, such as
// User-Agent.
//
// GBC: the bytes are those GBC's client sends (Request.Write): no
// Accept-Encoding (GBC's client does not ask for compression) and a
// Content-Length from the body read into memory; the body is read even
// when body is false and then given back as a reader of the same bytes.
//
//gbc:param req=mut
func DumpRequestOut(req *http.Request, body bool) ([]byte, error) {
	if err := validHeader(req.Header); err != nil {
		return nil, err
	}
	data, err := slurp(req.Body)
	if err != nil {
		return nil, err
	}
	refill(req, data)
	noBody := req.Body != nil && isNoBody(req.Body)
	var buf bytes.Buffer
	err = req.Write(&buf)
	if noBody {
		req.Body = http.NoBody
	} else {
		refill(req, data)
	}
	if err != nil {
		return nil, err
	}
	dump := buf.Bytes()

	// If the body is not wanted, cut it off.
	if !body {
		if i := bytes.Index(dump, []byte("\r\n\r\n")); i >= 0 {
			dump = dump[:i+4]
		}
	}
	return dump, nil
}

// validHeader is the check Go's Transport makes before it sends a
// request (httpguts.ValidHeaderFieldName/Value), keys in sorted order.
//
//gbc:param h=ref
func validHeader(h http.Header) error {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !validFieldName(k) {
			return fmt.Errorf("net/http: invalid header field name %q", k)
		}
		for i := 0; i < len(h[k]); i++ {
			v := h[k][i] + ""
			for j := 0; j < len(v); j++ {
				if c := v[j]; c < ' ' && c != '\t' || c == 0x7f {
					return fmt.Errorf("net/http: invalid header field value for %q", k)
				}
			}
		}
	}
	return nil
}

func validFieldName(k string) bool {
	if k == "" {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		if c <= ' ' || c >= 0x7f || strings.IndexByte("\"(),/:;<=>?@[\\]{}", c) >= 0 {
			return false
		}
	}
	return true
}

// Return value if nonempty, def otherwise.
func valueOrDefault(value, def string) string {
	if value != "" {
		return value
	}
	return def
}

// appendHeaderSubset is Header.WriteSubset: the keys sorted, each value
// with newlines replaced by spaces and surrounding white space trimmed.
//
//gbc:param h=ref
func appendHeaderSubset(b []byte, h http.Header, exclude []string) []byte {
	keys := make([]string, 0, len(h))
	for k := range h {
		skip := false
		for _, e := range exclude {
			if e == k {
				skip = true
			}
		}
		if !skip {
			keys = append(keys, k)
		}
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

// DumpRequest returns the given request in its HTTP/1.x wire
// representation. It should only be used by servers to debug client
// requests. The returned representation is an approximation only;
// some details of the initial request are lost while parsing it into
// an [http.Request]. In particular, the order and case of header field
// names are lost. The order of values in multi-valued headers is kept
// intact. HTTP/2 requests are dumped in HTTP/1.x form, not in their
// original binary representations.
//
// If body is true, DumpRequest also returns the body. To do so, it
// consumes req.Body and then replaces it with a new [io.ReadCloser]
// that yields the same bytes. If DumpRequest returns an error,
// the state of req is undefined.
//
// The documentation for [http.Request.Write] details which fields
// of req are included in the dump.
//
// GBC: Request has no TransferEncoding field, so a chunked request's
// body is dumped as it was read (not re-chunked) and without
// Transfer-Encoding.
//
//gbc:param req=mut
func DumpRequest(req *http.Request, body bool) ([]byte, error) {
	var data []byte
	if body && req.Body != nil {
		d, err := slurp(req.Body)
		if err != nil {
			return nil, err
		}
		refill(req, d)
		data = d
	}

	// By default, print out the unmodified req.RequestURI, which
	// is always set for incoming server requests. But because we
	// previously used req.URL.RequestURI and the docs weren't
	// always so clear about when to use DumpRequest vs
	// DumpRequestOut, fall back to the old way if the caller
	// provides a non-server Request.
	reqURI := req.RequestURI
	if reqURI == "" {
		reqURI = req.URL.RequestURI()
	}

	b := []byte(fmt.Sprintf("%s %s HTTP/%d.%d\r\n", valueOrDefault(req.Method, "GET"),
		reqURI, req.ProtoMajor, req.ProtoMinor))

	absRequestURI := strings.HasPrefix(req.RequestURI, "http://") || strings.HasPrefix(req.RequestURI, "https://")
	if !absRequestURI {
		host := req.Host
		if host == "" && req.URL != nil {
			host = req.URL.Host
		}
		if host != "" {
			b = append(b, "Host: "+host+"\r\n"...)
		}
	}

	b = appendHeaderSubset(b, req.Header, []string{"Host", "Transfer-Encoding", "Trailer"})

	b = append(b, "\r\n"...)

	if body && req.Body != nil {
		b = append(b, data...)
	}
	return b, nil
}

// DumpResponse is like DumpRequest but dumps a response.
//
// GBC: with body false the response's body is not read: the header is
// written for an empty body (Go's failureToReadBody).
//
//gbc:param resp=mut
func DumpResponse(resp *http.Response, body bool) ([]byte, error) {
	var b bytes.Buffer
	savecl := resp.ContentLength
	if !body || resp.Body == nil {
		//gbc:take
		save := resp.Body
		resp.Body = io.NopCloser(strings.NewReader(""))
		err := resp.Write(&b)
		resp.Body = save
		resp.ContentLength = savecl
		if err != nil && body {
			return nil, err
		}
		// !body: the only error is the length mismatch of the empty
		// body, Go's errNoBody.
		return b.Bytes(), nil
	}
	data, err := slurp(resp.Body)
	if err != nil {
		return nil, err
	}
	noBody := isNoBody(resp.Body)
	if !noBody {
		resp.Body = io.NopCloser(bytes.NewReader(data))
	}
	err = resp.Write(&b)
	if !noBody {
		resp.Body = io.NopCloser(bytes.NewReader(data))
	}
	resp.ContentLength = savecl
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
