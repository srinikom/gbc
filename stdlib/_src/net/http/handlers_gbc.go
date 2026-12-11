//go:build gbc

package http

// Handler wrappers (docs/design/0078-os-net-http-slog-coverage.md
// decision 3): StripPrefix, MaxBytesHandler, AllowQuerySemicolons,
// TimeoutHandler and ServeMux.Handler. Go hands the inner handler a
// shallow copy of the request; GBC lends the same request, changed for
// the call: the URL is swapped for a changed copy and put back after
// it, so the inner handler's changes to the URL stay its own, but its
// assignments to other Request fields are seen by the outer handler
// (docs/limitations.md).

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrHandlerTimeout is returned on [ResponseWriter] Write calls in
// handlers which have timed out.
var ErrHandlerTimeout = errors.New("http: Handler timeout")

// withURL calls h with r's URL replaced by u, then puts r's URL back
// (not when h panics: a handler recovering the panic sees u).
func withURL(h ref[Handler], w mut[ResponseWriter], r mut[Request], u *url.URL) {
	old := take(r.URL)
	r.URL = u
	h.ServeHTTP(w, r)
	r.URL = old
}

type stripPrefix struct {
	prefix string
	h      Handler
}

func (s ref[stripPrefix]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	p := strings.TrimPrefix(&r.URL.Path, &s.prefix)
	rp := strings.TrimPrefix(&r.URL.RawPath, &s.prefix)
	if len(p) < len(r.URL.Path) && (r.URL.RawPath == "" || len(rp) < len(r.URL.RawPath)) {
		u := new(clone(*r.URL))
		u.Path = p
		u.RawPath = rp
		withURL(&s.h, w, r, u)
		return
	}
	NotFound(w, r)
}

// StripPrefix returns a handler that serves HTTP requests by removing
// the given prefix from the request URL's Path (and RawPath if set)
// and invoking the handler h.
//
// StripPrefix handles a request for a path that doesn't begin with
// prefix by replying with an HTTP 404 not found error. The prefix must
// match exactly: if the prefix in the request contains escaped
// characters the reply is also an HTTP 404 not found error.
func StripPrefix(prefix ref[string], h Handler) Handler {
	if *prefix == "" {
		return h
	}
	return new(stripPrefix{prefix: clone(*prefix), h: h})
}

type maxBytesHandler struct {
	h Handler
	n int64
}

func (m ref[maxBytesHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	if r.Body != nil {
		body := take(r.Body)
		r.Body = MaxBytesReader(w, body, m.n)
	}
	m.h.ServeHTTP(w, r)
}

// MaxBytesHandler returns a [Handler] that runs h with its
// [ResponseWriter] and [Request.Body] wrapped by a MaxBytesReader.
func MaxBytesHandler(h Handler, n int64) Handler {
	return new(maxBytesHandler{h: h, n: n})
}

type querySemicolons struct{ h Handler }

func (q ref[querySemicolons]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	if strings.Contains(&r.URL.RawQuery, &";") {
		u := new(clone(*r.URL))
		u.RawQuery = strings.ReplaceAll(&r.URL.RawQuery, &";", &"&")
		withURL(&q.h, w, r, u)
		return
	}
	q.h.ServeHTTP(w, r)
}

// AllowQuerySemicolons returns a handler that serves requests by
// converting any unescaped semicolons in the URL query to ampersands,
// and invoking the handler h.
func AllowQuerySemicolons(h Handler) Handler {
	return new(querySemicolons{h: h})
}

// sharedHandler is a route's handler handed out by ServeMux.Handler: the
// mux keeps its own reference.
type sharedHandler struct{ h arc[Handler] }

func (s ref[sharedHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	s.h.ServeHTTP(w, r)
}

// methodNotAllowed answers 405 with the methods the path allows.
type methodNotAllowed struct{ allow string }

func (m ref[methodNotAllowed]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	w.Header().Set(&"Allow", &m.allow)
	Error(w, &"Method Not Allowed", StatusMethodNotAllowed)
}

type timeoutHandler struct {
	h   Handler
	dt  time.Duration
	msg string
}

// timeoutWriter buffers the inner handler's response; a Write after
// the deadline fails with ErrHandlerTimeout.
type timeoutWriter struct {
	header Header
	ctx    context.Context
	state  mutex[timeoutState]
}

type timeoutState struct {
	code        int
	wroteHeader bool
	wbuf        []byte
}

func (tw mut[timeoutWriter]) Header() mut[Header] { return mut(tw.header) }

func (tw mut[timeoutWriter]) WriteHeader(code int) {
	if code < 100 || code > 999 {
		panic("invalid WriteHeader code " + strconv.Itoa(code))
	}
	g := tw.state.Lock()
	if tw.ctx.Err() != nil || g.wroteHeader {
		return
	}
	g.wroteHeader = true
	g.code = code
}

func (tw ref[timeoutWriter]) Write(p view[byte]) (int, error) {
	if tw.ctx.Err() != nil {
		return 0, ErrHandlerTimeout
	}
	g := tw.state.Lock()
	if !g.wroteHeader {
		g.wroteHeader = true
		g.code = StatusOK
	}
	g.wbuf = append(g.wbuf, p...)
	return len(p), nil
}

func (t ref[timeoutHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	ctx, cancel := context.WithTimeout(r.Context(), t.dt)
	defer cancel()
	old := take(r.ctx)
	r.ctx = clone(ctx)
	tw := timeoutWriter{header: Header{}, ctx: ctx, state: mutex(timeoutState{})}
	var tr mut[ResponseWriter] = mut(tw)
	t.h.ServeHTTP(tr, r)
	r.ctx = old
	err := tw.ctx.Err()
	if err == nil {
		dst := w.Header()
		for k, vv := range tw.header {
			dst[clone(k)] = clone(*vv)
		}
		g := tw.state.Lock()
		if !g.wroteHeader {
			g.code = StatusOK
		}
		w.WriteHeader(g.code)
		w.Write(g.wbuf[:])
		return
	}
	w.WriteHeader(StatusServiceUnavailable)
	if errors.Is(&err, &context.DeadlineExceeded) {
		if t.msg != "" {
			w.Write([]byte(t.msg)[:])
		} else {
			w.Write([]byte("<html><head><title>Timeout</title></head><body><h1>Timeout</h1></body></html>")[:])
		}
	}
}

// TimeoutHandler returns a [Handler] that runs h with the given time
// limit. The new Handler calls h.ServeHTTP to handle each request, but
// if a call runs for longer than its time limit, the handler responds
// with a 503 Service Unavailable error and the given message in its
// body. (If msg is empty, a suitable default message will be sent.)
// After such a timeout, writes by h to its [ResponseWriter] will return
// [ErrHandlerTimeout].
//
// GBC: h runs on the request's goroutine with a context cancelled at
// the time limit; the 503 is sent when h returns, since h borrows the
// request and the writer (a handler that ignores its context delays
// it; docs/limitations.md).
func TimeoutHandler(h Handler, dt time.Duration, msg ref[string]) Handler {
	return new(timeoutHandler{h: h, dt: dt, msg: clone(*msg)})
}
