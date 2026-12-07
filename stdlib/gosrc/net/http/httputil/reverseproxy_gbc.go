//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package httputil

// GBC syntax (M75 T8, docs/design/0069-net-extras.md decision 7, amended
// 2026-12-06): ReverseProxy's function fields are lock-guarded closures,
// mutex[*func(...)]. A Handler is shared by every connection, so its
// ServeHTTP has a shared receiver; calling an owning closure is an
// exclusive use, which each field's own lock provides (as HandleFunc's
// routes). Calls of one field are serialized: a slow Director
// serializes proxying. A hook that uses the field it is stored in
// waits for itself (the translator rejects it in Go code). Go code
// assigns, calls and compares the fields as in Go; the translator
// rewrites those uses (internal/translate/lockedfuncs.go).

import (
	"errors"
	"net/http"
	"net/url"
	"time"
)

// ReverseProxy is an HTTP Handler that takes an incoming request and
// sends it to another server, proxying the response back to the
// client.
//
// GBC: errors are logged with log.Printf and answered with 502 Bad
// Gateway unless ErrorHandler is set. The response body is read whole
// before it is written (FlushInterval is ignored), and protocol upgrades
// are answered as errors. No ErrorLog field.
type ReverseProxy struct {
	// Rewrite must be a function which modifies
	// the request into a new request to be sent
	// using Transport. Its response is then copied
	// back to the original client unmodified.
	// Rewrite must not access the provided ProxyRequest
	// or its contents after returning.
	//
	// At most one of Rewrite or Director may be set.
	Rewrite mutex[*func(r mut[ProxyRequest])]

	// Director is a function which modifies
	// the request into a new request to be sent
	// using Transport. Its response is then copied
	// back to the original client unmodified.
	// Director must not access the provided Request
	// after returning.
	//
	// At most one of Rewrite or Director may be set.
	Director mutex[*func(req mut[http.Request])]

	// The transport used to perform proxy requests.
	// If nil, http.DefaultTransport is used.
	Transport http.RoundTripper

	// FlushInterval specifies the flush interval
	// to flush to the client while copying the
	// response body. GBC: ignored (the body is buffered).
	FlushInterval time.Duration

	// BufferPool optionally specifies a buffer pool to
	// get byte slices for use by io.CopyBuffer when
	// copying HTTP response bodies. GBC: not used.
	BufferPool BufferPool

	// ModifyResponse is an optional function that modifies the
	// Response from the backend. It is called if the backend
	// returns a response at all, with any HTTP status code.
	// If the backend is unreachable, the optional ErrorHandler is
	// called without any call to ModifyResponse.
	//
	// If ModifyResponse returns an error, ErrorHandler is called
	// with its error value. If ErrorHandler is nil, its default
	// implementation is used.
	ModifyResponse mutex[*func(r mut[http.Response]) error]

	// ErrorHandler is an optional function that handles errors
	// reaching the backend or errors from ModifyResponse.
	//
	// If nil, the default is to log the provided error and return
	// a 502 Status Bad Gateway response.
	ErrorHandler mutex[*func(w mut[http.ResponseWriter], r mut[http.Request], err error)]
}

// NewSingleHostReverseProxy returns a new [ReverseProxy] that routes
// URLs to the scheme, host, and base path provided in target. If the
// target's path is "/base" and the incoming request was for "/dir",
// the target request will be for /base/dir.
//
// NewSingleHostReverseProxy does not rewrite the Host header.
func NewSingleHostReverseProxy(target *url.URL) *ReverseProxy {
	director := &func(req mut[http.Request]) {
		rewriteRequestURL(req, &*target)
	}
	return new(ReverseProxy{Director: mutex(director)})
}

// handleError calls ErrorHandler, or logs err and answers 502.
func (p ref[ReverseProxy]) handleError(rw mut[http.ResponseWriter], req mut[http.Request], err error) {
	g := p.ErrorHandler.Lock()
	if *g != nil {
		(*g)(rw, req, err)
		return
	}
	g.Unlock()
	proxyError(rw, err)
}

// modifyResponse calls ModifyResponse; false when it failed (the error
// was handled).
func (p ref[ReverseProxy]) modifyResponse(rw mut[http.ResponseWriter], res mut[http.Response], req mut[http.Request]) bool {
	var err error
	{
		g := p.ModifyResponse.Lock()
		if *g == nil {
			return true
		}
		err = (*g)(res)
	}
	if err != nil {
		res.Body.Close()
		p.handleError(rw, req, err)
		return false
	}
	return true
}

func (p ref[ReverseProxy]) ServeHTTP(rw mut[http.ResponseWriter], req mut[http.Request]) {
	outreq := newOutRequest(req)

	hasDirector := *p.Director.Lock() != nil
	hasRewrite := *p.Rewrite.Lock() != nil
	if hasDirector == hasRewrite {
		p.handleError(rw, req, errors.New("ReverseProxy must have exactly one of Director or Rewrite set"))
		return
	}

	if hasDirector {
		g := p.Director.Lock()
		if *g != nil {
			(*g)(mut(*outreq))
		}
	}
	if err := prepareOutRequest(&*req, mut(*outreq), hasDirector); err != nil {
		p.handleError(rw, req, err)
		return
	}

	if hasRewrite {
		in := req.Clone(req.Context())
		pr := ProxyRequest{In: in, Out: outreq}
		{
			g := p.Rewrite.Lock()
			if *g != nil {
				(*g)(mut(pr))
			}
		}
		outreq = take(pr.Out)
		if outreq == nil {
			p.handleError(rw, req, errors.New("ReverseProxy Rewrite set ProxyRequest.Out to nil"))
			return
		}
	} else {
		setForwardedFor(&*req, mut(*outreq))
	}
	finishOutRequest(mut(*outreq))

	var res *http.Response
	var err error
	if p.Transport != nil {
		res, err = p.Transport.RoundTrip(&*outreq)
	} else {
		res, err = http.DefaultTransport.RoundTrip(&*outreq)
	}
	if err != nil {
		p.handleError(rw, mut(*outreq), err)
		return
	}

	if res.StatusCode == http.StatusSwitchingProtocols {
		if !p.modifyResponse(rw, mut(*res), mut(*outreq)) {
			return
		}
		res.Body.Close()
		p.handleError(rw, mut(*outreq), errors.New("protocol upgrades are not supported"))
		return
	}

	removeHopByHopHeaders(mut(res.Header))

	if !p.modifyResponse(rw, mut(*res), mut(*outreq)) {
		return
	}

	writeResponse(rw, mut(*res))
}
