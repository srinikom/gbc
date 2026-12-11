//go:build gbc

package http

// Transport, proxies and file transports (M99 T9,
// docs/design/0078-os-net-http-slog-coverage.md; 0050 decision 11):
// GBC syntax, because Transport.Proxy is a thread-safe owning closure
// (0078 decision 3 (C)'s form) and a registered protocol is shared
// with the transport's clones behind a reference count.

import (
	"errors"
	"io/fs"
	"net/url"
	"strconv"
)

// Transport is GBC's RoundTripper: one connection per request, the
// whole response read before RoundTrip returns (0050 decision 11), so
// there is no connection pool (CloseIdleConnections and CancelRequest
// do nothing). Proxy and the protocols of RegisterProtocol are its
// only settings; Go's other fields are not provided.
type Transport struct {
	// Proxy specifies a function to return a proxy for a given
	// Request. If the function returns a non-nil error, the
	// request is aborted with the provided error.
	//
	// GBC supports http:// proxies only (no CONNECT tunnels, TLS or
	// SOCKS: docs/limitations.md). If Proxy is nil or returns a nil
	// *URL, no proxy is used.
	//
	// GBC: a thread-safe owning closure (0078 decision 3 (C)): one
	// Transport serves every goroutine of a shared Client at once. A
	// function that is not thread-safe becomes one through
	// LockedProxy, whose calls are serialized.
	Proxy *func(sync, req ref[Request]) (*url.URL, error)

	// the protocols of RegisterProtocol
	alt []altProto
}

type altProto struct {
	scheme string
	rt     arc[RoundTripper]
}

// LockedProxy (GBC) makes a Transport.Proxy function of an owning
// closure that is not thread-safe: each call holds the closure's own
// lock, so the requests' calls are serialized (0078 decision 3 (C)'s
// fallback, which gbc translate writes for such a Go Proxy function
// and lists in -explain).
func LockedProxy(f *func(req ref[Request]) (*url.URL, error)) *func(sync, req ref[Request]) (*url.URL, error) {
	m := mutex(f)
	return &func(req ref[Request]) (*url.URL, error) {
		g := m.Lock()
		return (*g)(req)
	}
}

// DefaultTransport is the default implementation of [Transport] and is
// used by [DefaultClient]. It uses HTTP proxies as directed by the
// environment variables HTTP_PROXY and NO_PROXY (or the lowercase
// versions thereof).
var DefaultTransport RoundTripper = new(Transport{Proxy: &func(req ref[Request]) (*url.URL, error) {
	return ProxyFromEnvironment(req)
}})

// defaultRoundTrip is the round trip of a Client without a Transport:
// DefaultTransport's (the environment's proxy).
func defaultRoundTrip(req ref[Request]) (*Response, error) {
	proxy, err := ProxyFromEnvironment(req)
	if err != nil {
		return nil, err
	}
	return req.send(proxy)
}

// RoundTrip implements the [RoundTripper] interface: a request whose
// scheme has a registered protocol goes to it (unless it returns
// ErrSkipAltProtocol); an http request goes to the proxy Proxy names,
// or straight to its host.
func (t ref[Transport]) RoundTrip(req ref[Request]) (*Response, error) {
	if req.URL != nil {
		for i := range t.alt {
			a := &t.alt[i]
			if a.scheme == req.URL.Scheme {
				resp, err := a.rt.RoundTrip(req)
				if err != ErrSkipAltProtocol {
					return resp, err
				}
				break
			}
		}
	}
	var proxy *url.URL
	if t.Proxy != nil && req.URL != nil && req.URL.Scheme == "http" {
		p, err := t.Proxy(req)
		if err != nil {
			return nil, err
		}
		proxy = p
	}
	return req.send(proxy)
}

// RegisterProtocol registers a new protocol with scheme. The
// [Transport] will pass requests using the given scheme to rt. It is
// rt's responsibility to simulate HTTP request semantics.
//
// RegisterProtocol can be used by other packages to provide
// implementations of protocol schemes like "ftp" or "file".
//
// If rt.RoundTrip returns [ErrSkipAltProtocol], the Transport will
// handle the [Transport.RoundTrip] itself for that one request, as if
// the protocol were not registered.
//
// GBC: the Transport is borrowed exclusively (register protocols
// before sharing it; Go's is safe for concurrent use).
func (t mut[Transport]) RegisterProtocol(scheme ref[string], rt RoundTripper) {
	for i := range t.alt {
		if t.alt[i].scheme == *scheme {
			panic("protocol " + *scheme + " already registered")
		}
	}
	t.alt = append(t.alt, altProto{scheme: clone(*scheme), rt: arc(rt)})
}

// Clone returns a deep copy of t's exported fields. GBC: the Proxy
// closure and the registered protocols are shared by t and its clone
// (a closure is not copied): t is borrowed exclusively to put its
// Proxy behind a reference count.
func (t mut[Transport]) Clone() *Transport {
	t2 := new(Transport{})
	if t.Proxy != nil {
		p := arc(take(t.Proxy))
		p2 := clone(p)
		t.Proxy = &func(req ref[Request]) (*url.URL, error) {
			return (*p)(req)
		}
		t2.Proxy = &func(req ref[Request]) (*url.URL, error) {
			return (*p2)(req)
		}
	}
	for i := range t.alt {
		a := &t.alt[i]
		t2.alt = append(t2.alt, altProto{scheme: clone(a.scheme), rt: clone(a.rt)})
	}
	return t2
}

// CloseIdleConnections closes any connections which were previously
// connected from previous requests but are now sitting idle in a
// "keep-alive" state. GBC keeps no idle connections: it does nothing.
func (t ref[Transport]) CloseIdleConnections() {}

// CancelRequest cancels an in-flight request by closing its connection.
// Deprecated in Go: use [Request.WithContext]. GBC's client does not
// cancel requests (it does nothing).
func (t ref[Transport]) CancelRequest(req ref[Request]) {}

// envProxy caches the environment's proxy configuration, read once
// (Go's envProxyFunc).
var envProxy mutex[[]*proxyConfig] = mutex([]*proxyConfig{})

// ProxyFromEnvironment returns the URL of the proxy to use for a
// given request, as indicated by the environment variables
// HTTP_PROXY, HTTPS_PROXY and NO_PROXY (or the lowercase versions
// thereof). Requests use the proxy from the environment variable
// matching their scheme, unless excluded by NO_PROXY.
//
// The environment values may be either a complete URL or a
// "host[:port]", in which case the "http" scheme is assumed.
// An error is returned if the value is a different form.
//
// A nil URL and nil error are returned if no proxy is defined in the
// environment, or a proxy should not be used for the given request,
// as defined by NO_PROXY.
//
// As a special case, if req.URL.Host is "localhost" (with or without
// a port number), then a nil URL and nil error will be returned.
//
// The environment is read at the first call (as Go's).
func ProxyFromEnvironment(req ref[Request]) (*url.URL, error) {
	g := envProxy.Lock()
	if len(*g) == 0 {
		*g = append(*g, envProxyConfig())
	}
	return (*g)[0].proxyFor(&*req.URL)
}

// ProxyURL returns a proxy function (for use in a [Transport])
// that always returns the same URL (GBC: a copy of it).
func ProxyURL(fixedURL *url.URL) *func(sync, req ref[Request]) (*url.URL, error) {
	return &func(req ref[Request]) (*url.URL, error) {
		if fixedURL == nil {
			return nil, nil
		}
		return cloneURL(&fixedURL), nil
	}
}

// fileTransport implements RoundTripper for the 'file' protocol.
type fileTransport struct {
	fh fileHandler
}

// NewFileTransport returns a new [RoundTripper], serving the provided
// [FileSystem]. The returned RoundTripper ignores the URL host in its
// incoming requests, as well as most other properties of the
// request.
//
// The typical use case for NewFileTransport is to register the "file"
// protocol with a [Transport], as in:
//
//	t := &http.Transport{}
//	t.RegisterProtocol("file", http.NewFileTransport(http.Dir("/")))
//	c := &http.Client{Transport: t}
//	res, err := c.Get("file:///etc/passwd")
//	...
//
// GBC: the file handler runs on the calling goroutine and the whole
// body is read before RoundTrip returns (Go streams it from a
// goroutine through a pipe).
func NewFileTransport(fs FileSystem) RoundTripper {
	return new(fileTransport{fh: fileHandler{root: fs}})
}

// NewFileTransportFS returns a new [RoundTripper], serving the provided
// file system fsys. The returned RoundTripper ignores the URL host in its
// incoming requests, as well as most other properties of the
// request. The files provided by fsys must implement [io.Seeker].
func NewFileTransportFS(fsys fs.FS) RoundTripper {
	return NewFileTransport(FS(fsys))
}

func (t ref[fileTransport]) RoundTrip(req ref[Request]) (*Response, error) {
	if req.URL == nil {
		return nil, errors.New("http: nil Request.URL")
	}
	r := Request{
		Method:     clone(req.Method),
		URL:        cloneURL(&req.URL),
		Proto:      clone(req.Proto),
		ProtoMajor: req.ProtoMajor,
		ProtoMinor: req.ProtoMinor,
		Header:     req.Header.Clone(),
		Host:       clone(req.Host),
		Body:       NoBody,
	}
	if r.Header == nil {
		r.Header = make(Header)
	}
	pr := populateResponse{header: make(Header), state: mutex(populateState{})}
	var rw mut[ResponseWriter] = mut(pr)
	t.fh.ServeHTTP(rw, mut(r))
	return pr.finish(cloneURL(&req.URL)), nil
}

// populateResponse is the ResponseWriter of a file transport's handler
// (Go's populateResponse, without the pipe).
type populateResponse struct {
	header Header
	state  mutex[populateState]
}

type populateState struct {
	wroteHeader bool
	code        int
	hasContent  bool
	body        []byte
}

func (pr mut[populateResponse]) Header() mut[Header] { return mut(pr.header) }

func (pr mut[populateResponse]) WriteHeader(code int) {
	g := pr.state.Lock()
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	g.code = code
}

func (pr ref[populateResponse]) Write(p view[byte]) (int, error) {
	g := pr.state.Lock()
	if !g.wroteHeader {
		g.wroteHeader = true
		g.code = StatusOK
	}
	g.hasContent = true
	g.body = append(g.body, p...)
	return len(p), nil
}

// finish is Go's populateResponse.finish and sendResponse: a handler
// that wrote nothing answers 500; a response with content has
// ContentLength -1.
func (pr mut[populateResponse]) finish(reqURL *url.URL) *Response {
	g := pr.state.Lock()
	if !g.wroteHeader {
		g.wroteHeader = true
		g.code = 500
	}
	code := g.code
	resp := new(Response{
		Status:     strconv.Itoa(code) + " " + StatusText(code),
		StatusCode: code,
		Proto:      "HTTP/1.0",
		ProtoMajor: 1,
		Header:     take(pr.header),
		Close:      true,
		reqURL:     reqURL,
	})
	if g.hasContent {
		resp.ContentLength = -1
	}
	resp.Body = newBody(take(g.body))
	return resp
}
