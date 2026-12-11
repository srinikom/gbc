//go:build gbc

// Adapted from Go's net/http csrf.go (Copyright 2025 The Go Authors;
// BSD license): CrossOriginProtection (M99 T9,
// docs/design/0078-os-net-http-slog-coverage.md). GBC syntax: the
// protection is a shared handle (//gbc:shared arc, as slog's LevelVar)
// that the program and the handlers it returns hold together; its
// trusted origins and deny handler sit behind locks and its bypass
// patterns in a ServeMux (itself behind a read-write lock), where Go
// uses atomic pointers and a read-write mutex.

package http

import (
	"errors"
	"fmt"
	"net/url"
)

// CrossOriginProtection implements protections against [Cross-Site
// Request Forgery (CSRF)] by rejecting non-safe cross-origin browser
// requests.
//
// Cross-origin requests are currently detected with the
// [Sec-Fetch-Site] header, available in all browsers since 2023, or by
// comparing the hostname of the [Origin] header with the Host header.
//
// The GET, HEAD, and OPTIONS methods are [safe methods] and are always
// allowed. It's important that applications do not perform any state
// changing actions due to requests with safe methods.
//
// Requests without Sec-Fetch-Site or Origin headers are currently
// assumed to be either same-origin or non-browser requests, and are
// allowed.
//
// The zero value of CrossOriginProtection is valid and has no trusted
// origins or bypass patterns.
//
// GBC: *CrossOriginProtection is a handle (//gbc:shared arc); copies of
// the pointer clone the handle, and the handler Handler returns holds
// one. Its methods are safe for concurrent use, as Go's.
//
// [Sec-Fetch-Site]: https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Sec-Fetch-Site
// [Origin]: https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Origin
// [Cross-Site Request Forgery (CSRF)]: https://developer.mozilla.org/en-US/docs/Web/Security/Attacks/CSRF
// [safe methods]: https://developer.mozilla.org/en-US/docs/Glossary/Safe/HTTP
//
//gbc:shared arc
type CrossOriginProtection struct {
	s arc[copState]
}

type copState struct {
	bypass  ServeMux
	trusted rwmutex[map[string]bool]
	deny    mutex[[]arc[Handler]] // the deny handler, if set
}

// NewCrossOriginProtection returns a new [CrossOriginProtection] value.
func NewCrossOriginProtection() arc[CrossOriginProtection] {
	return arc(CrossOriginProtection{s: arc(copState{
		bypass:  ServeMux{routes: rwmutex([]muxEntry{})},
		trusted: rwmutex(map[string]bool{}),
		deny:    mutex([]arc[Handler]{}),
	})})
}

// AddTrustedOrigin allows all requests with an [Origin] header
// which exactly matches the given value.
//
// Origin header values are of the form "scheme://host[:port]".
//
// AddTrustedOrigin can be called concurrently with other methods
// or request handling, and applies to future requests.
//
// [Origin]: https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Origin
func (c ref[CrossOriginProtection]) AddTrustedOrigin(origin ref[string]) error {
	u, err := url.Parse(origin)
	if err != nil {
		return fmt.Errorf(&"invalid origin %q: %w", clone(*origin), err)
	}
	if u.Scheme == "" {
		return fmt.Errorf(&"invalid origin %q: scheme is required", clone(*origin))
	}
	if u.Host == "" {
		return fmt.Errorf(&"invalid origin %q: host is required", clone(*origin))
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf(&"invalid origin %q: path, query, and fragment are not allowed", clone(*origin))
	}
	g := c.s.trusted.Lock()
	(*g)[clone(*origin)] = true
	return nil
}

// noopHandler is the handler of the bypass patterns (Go's
// sentinelHandler); a request matches a bypass pattern when the bypass
// mux finds a registered handler for it.
type noopHandler struct{}

func (h ref[noopHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {}

// AddInsecureBypassPattern permits all requests that match the given
// pattern.
//
// The pattern syntax and precedence rules are the same as [ServeMux].
// Only requests that match the pattern directly are permitted. Those
// that ServeMux would redirect to a pattern (e.g. after cleaning the
// path or adding a trailing slash) are not.
//
// AddInsecureBypassPattern panics if the pattern conflicts with one
// already registered, or if the pattern is syntactically invalid (for
// example, an improperly formed wildcard).
//
// AddInsecureBypassPattern can be called concurrently with other
// methods or request handling, and applies to future requests.
func (c ref[CrossOriginProtection]) AddInsecureBypassPattern(pattern ref[string]) {
	c.s.bypass.Handle(pattern, new(noopHandler{}))
}

// SetDenyHandler sets a handler to invoke when a request is rejected.
// The default error handler responds with a 403 Forbidden status.
//
// SetDenyHandler can be called concurrently with other methods
// or request handling, and applies to future requests.
//
// Check can be used to call the handler directly.
func (c ref[CrossOriginProtection]) SetDenyHandler(h Handler) {
	g := c.s.deny.Lock()
	*g = []arc[Handler]{}
	if h != nil {
		*g = append(*g, arc(h))
	}
}

// Check applies cross-origin checks to a request.
// It returns an error if the request should be rejected.
func (c ref[CrossOriginProtection]) Check(req ref[Request]) error {
	return copCheck(&*c.s, req)
}

func copCheck(c ref[copState], req ref[Request]) error {
	switch req.Method {
	case "GET", "HEAD", "OPTIONS":
		// Safe methods are always allowed.
		return nil
	}

	switch req.Header.Get(&"Sec-Fetch-Site") {
	case "":
		// No Sec-Fetch-Site header is present.
		// Fallthrough to check the Origin header.
	case "same-origin", "none":
		return nil
	default:
		if copExempt(c, req) {
			return nil
		}
		return errCrossOriginRequest
	}

	origin := req.Header.Get(&"Origin")
	if origin == "" {
		// Neither Sec-Fetch-Site nor Origin headers are present.
		// Either the request is same-origin or not a browser request.
		return nil
	}

	if o, err := url.Parse(&origin); err == nil && o.Host == req.Host {
		// The Origin header matches the Host header. Note that the Host header
		// doesn't include the scheme, so we don't know if this might be an
		// HTTP→HTTPS cross-origin request. We fail open, since all modern
		// browsers support Sec-Fetch-Site since 2023, and running an older
		// browser makes a clear security trade-off already. Sites can mitigate
		// this with HTTP Strict Transport Security (HSTS).
		return nil
	}

	if copExempt(c, req) {
		return nil
	}
	return errCrossOriginRequestFromOldBrowser
}

var (
	errCrossOriginRequest               = errors.New("cross-origin request detected from Sec-Fetch-Site header")
	errCrossOriginRequestFromOldBrowser = errors.New("cross-origin request detected, and/or browser is out of date: " +
		"Sec-Fetch-Site is missing, and Origin does not match Host")
)

// copExempt checks the bypasses which require taking a lock, and should
// be deferred until the last moment.
func copExempt(c ref[copState], req ref[Request]) bool {
	_, _, _, _, bypass := c.bypass.find(req)
	if bypass {
		return true
	}
	origin := req.Header.Get(&"Origin")
	g := c.trusted.RLock()
	_, ok := (*g)[origin]
	return origin != "" && ok
}

// copHandler is the handler Handler returns.
type copHandler struct {
	c arc[copState]
	h Handler
}

func (p ref[copHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	if err := copCheck(&*p.c, r); err != nil {
		g := p.c.deny.Lock()
		if len(*g) > 0 {
			deny := clone((*g)[0])
			g.Unlock()
			deny.ServeHTTP(w, r)
			return
		}
		g.Unlock()
		msg := err.Error()
		Error(w, &msg, StatusForbidden)
		return
	}
	p.h.ServeHTTP(w, r)
}

// Handler returns a handler that applies cross-origin checks
// before invoking the handler h.
//
// If a request fails cross-origin checks, the request is rejected
// with a 403 Forbidden status or handled with the handler passed
// to [CrossOriginProtection.SetDenyHandler].
func (c ref[CrossOriginProtection]) Handler(h Handler) Handler {
	return new(copHandler{c: clone(c.s), h: h})
}
