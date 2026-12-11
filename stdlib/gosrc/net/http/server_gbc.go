//go:build gbc

package http

// The server (docs/design/0050-networking.md decisions 5-10): GBC
// syntax, because handlers borrow the response writer and the request
// (mut[...]) and the mux keeps owning closures behind mutexes.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A ResponseWriter is used by an HTTP handler to construct an HTTP
// response. Header returns the header map that WriteHeader (or the
// first Write) sends; Write appends to the response body, through a
// shared receiver so a ResponseWriter is an io.Writer.
type ResponseWriter interface {
	Header(mut) mut[Header]
	Write(p view[byte]) (int, error)
	WriteHeader(mut, statusCode int)
}

// A Handler responds to an HTTP request. ServeHTTP takes a shared
// receiver: one Handler serves every connection concurrently (0050
// decision 8).
type Handler interface {
	ServeHTTP(w mut[ResponseWriter], r mut[Request])
}

// The HandlerFunc type is an adapter to allow the use of ordinary
// functions as HTTP handlers. GBC: a thread-safe owning closure
// (docs/design/0078-os-net-http-slog-coverage.md decision 3 (C)): its
// captures are moved in and only read, all thread-safe, so one
// HandlerFunc serves every connection at once. A function that is not
// thread-safe (it changes what it captures, or its captures are not
// known) becomes a HandlerFunc through LockedHandlerFunc, whose calls
// are serialized.
type HandlerFunc *func(sync, w mut[ResponseWriter], r mut[Request])

// ServeHTTP calls f(w, r).
func (f ref[HandlerFunc]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	(*f)(w, r)
}

// LockedHandlerFunc (GBC) makes a HandlerFunc of an owning closure that
// is not thread-safe: each call holds the closure's own lock, so its
// calls are serialized (0050 decision 8; 0078 decision 3 (C)'s
// fallback, which gbc translate writes for such a Go handler and lists
// in -explain). A handler that calls back into itself deadlocks.
func LockedHandlerFunc(f *func(w mut[ResponseWriter], r mut[Request])) HandlerFunc {
	m := mutex(f)
	return HandlerFunc(&func(w mut[ResponseWriter], r mut[Request]) {
		g := m.Lock()
		(*g)(w, r)
	})
}

// notFoundHandler replies 404.
type notFoundHandler struct{}

func (h ref[notFoundHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	NotFound(w, r)
}

// NotFoundHandler returns a simple request handler that replies to each
// request with a "404 page not found" reply.
func NotFoundHandler() Handler { return new(notFoundHandler{}) }

// redirectHandler redirects every request.
type redirectHandler struct {
	url  string
	code int
}

func (h ref[redirectHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	Redirect(w, r, &h.url, h.code)
}

// RedirectHandler returns a request handler that redirects each request
// it receives to the given url using the given status code.
func RedirectHandler(url ref[string], code int) Handler {
	return new(redirectHandler{url: clone(*url), code: code})
}

// Error replies to the request with the specified error message and
// HTTP code. It does not end the handler; the error message should be
// plain text.
func Error(w mut[ResponseWriter], error ref[string], code int) {
	h := w.Header()
	h.Del(&"Content-Length")
	h.Set(&"Content-Type", &"text/plain; charset=utf-8")
	h.Set(&"X-Content-Type-Options", &"nosniff")
	w.WriteHeader(code)
	fmt.Fprintln(w, *error)
}

// SetCookie adds a Set-Cookie header to the provided [ResponseWriter]'s headers.
// The provided cookie must have a valid Name. Invalid cookies may be
// silently dropped.
func SetCookie(w mut[ResponseWriter], cookie ref[Cookie]) {
	v := cookie.String()
	if v != "" {
		h := w.Header()
		h.Add(&"Set-Cookie", &v)
	}
}

// The Flusher interface is implemented by ResponseWriters that allow
// an HTTP handler to flush buffered data to the client. GBC's server
// sends the response when the handler returns (0050 decision 7), so
// its Flush does nothing.
type Flusher interface {
	// Flush sends any buffered data to the client.
	Flush()
}

// NotFound replies to the request with an HTTP 404 not found error.
func NotFound(w mut[ResponseWriter], r mut[Request]) {
	Error(w, &"404 page not found", StatusNotFound)
}

// Redirect replies to the request with a redirect to url, which may be
// a path relative to the request path.
func Redirect(w mut[ResponseWriter], r mut[Request], url ref[string], code int) {
	p := r.URL.EscapedPath()
	u := redirectTarget(p, clone(*url))
	h := w.Header()
	_, hadCT := (*h)["Content-Type"]
	loc := hexEscapeNonASCII(&u)
	h.Set(&"Location", &loc)
	if !hadCT && (r.Method == "GET" || r.Method == "HEAD") {
		h.Set(&"Content-Type", &"text/html; charset=utf-8")
	}
	w.WriteHeader(code)
	if !hadCT && r.Method == "GET" {
		body := "<a href=\"" + htmlEscape(&u) + "\">" + StatusText(code) + "</a>.\n"
		fmt.Fprintln(w, body)
	}
}

// A ServeMux matches each request against its patterns (Go 1.22's
// syntax, pattern.go: [METHOD ][HOST]/[PATH] with {name}, {name...} and
// {$}) and calls the handler of the most specific one (0078 decision
// 14): a host pattern before one without, the request's method before
// GET for HEAD before any method, then per segment a literal before
// {name} before {name...} (Go's routing tree). Its routes are behind a
// read-write lock, so registering takes a shared receiver and the
// package-level DefaultServeMux works (0050 decision 9). Patterns are
// matched one by one (Go indexes them in a tree).
type ServeMux struct {
	routes rwmutex[[]muxEntry]
}

type muxEntry struct {
	pat *pattern
	h   arc[Handler]
}

// NewServeMux allocates and returns a new ServeMux.
func NewServeMux() *ServeMux { return new(ServeMux{routes: rwmutex([]muxEntry{})}) }

// DefaultServeMux is the default ServeMux used by Serve.
var DefaultServeMux *ServeMux = new(ServeMux{routes: rwmutex([]muxEntry{})})

// Handle registers the handler for the given pattern. It panics if the
// pattern is invalid or conflicts with a registered one.
func (mux ref[ServeMux]) Handle(pattern ref[string], handler Handler) {
	if *pattern == "" {
		panic("http: invalid pattern")
	}
	if handler == nil {
		panic("http: nil handler")
	}
	mux.register(pattern, arc(handler))
}

// HandleFunc registers the handler function for the given pattern.
// GBC: a HandlerFunc (thread-safe, or LockedHandlerFunc's).
func (mux ref[ServeMux]) HandleFunc(pattern ref[string], handler HandlerFunc) {
	if *pattern == "" {
		panic("http: invalid pattern")
	}
	if handler == nil {
		panic("http: nil handler")
	}
	var h Handler = new(handler)
	mux.register(pattern, arc(h))
}

func (mux ref[ServeMux]) register(pattern ref[string], h arc[Handler]) {
	pat, err := parsePattern(pattern)
	if err != "" {
		panic("parsing " + strconv.Quote(pattern) + ": " + err)
	}
	g := mux.routes.Lock()
	for i := range *g {
		e := &(*g)[i]
		if pat.conflictsWith(&*e.pat) {
			msg := "pattern " + strconv.Quote(&pat.str) + " (registered at unknown location) conflicts with pattern " + strconv.Quote(&e.pat.str) + " (registered at unknown location):\n" + describeConflict(&*pat, &*e.pat)
			g.Unlock()
			panic(msg)
		}
	}
	*g = append(*g, muxEntry{pat: pat, h: h})
}

// Handle registers the handler for the given pattern in
// DefaultServeMux.
func Handle(pattern ref[string], handler Handler) {
	DefaultServeMux.Handle(pattern, handler)
}

// HandleFunc registers the handler function for the given pattern in
// DefaultServeMux.
func HandleFunc(pattern ref[string], handler HandlerFunc) {
	DefaultServeMux.HandleFunc(pattern, handler)
}

// ServeHTTP dispatches the request to the handler whose pattern most
// closely matches the request URL, setting r.Pattern and the values
// PathValue returns.
func (mux ref[ServeMux]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	if r.RequestURI == "*" {
		if r.ProtoAtLeast(1, 1) {
			w.Header().Set(&"Connection", &"close")
		}
		w.WriteHeader(StatusBadRequest)
		return
	}
	h, pattern, names, matches, _ := mux.find(r)
	r.Pattern = pattern
	r.pathNames = names
	r.matches = matches
	h.ServeHTTP(w, r)
}

// Handler returns the handler to use for the given request, consulting
// r.Method, r.Host and r.URL.Path, and the pattern that matched it (for
// a redirect, the pattern the redirected path matches; empty for a 405
// or a 404). GBC: a route's handler is shared with the mux, handed out
// behind a reference count.
func (mux ref[ServeMux]) Handler(r ref[Request]) (Handler, string) {
	h, pattern, _, _, _ := mux.find(r)
	return h, pattern
}

// muxMatch is Go's routingNode.match over the routes: the index of the
// pattern Go's tree finds for host, method and path (-1 if none) and
// its wildcard values. A pattern of the request's host comes before one
// without a host, the request's method before GET (for HEAD) before
// none, then the smaller rank (pattern.matchPath).
func muxMatch(es ref[[]muxEntry], host ref[string], method ref[string], path ref[string]) (int, []string) {
	best := -1
	bestKey := 0
	bestRank := ""
	var bestMatches []string
	for i := range *es {
		e := &(*es)[i]
		hk := 0
		if e.pat.host == "" {
			hk = 1
		} else if e.pat.host != *host {
			continue
		}
		mk := 0
		if e.pat.method == *method {
		} else if e.pat.method == "GET" && *method == "HEAD" {
			mk = 1
		} else if e.pat.method == "" {
			mk = 2
		} else {
			continue
		}
		ok, rank, ms := e.pat.matchPath(path)
		if !ok {
			continue
		}
		key := hk*3 + mk
		if best < 0 || key < bestKey || key == bestKey && rank < bestRank {
			best = i
			bestKey = key
			bestRank = rank
			bestMatches = ms
		}
	}
	return best, bestMatches
}

// muxExact reports whether route n matches path exactly (Go's
// exactMatch); false for no route.
func muxExact(es ref[[]muxEntry], n int, path ref[string]) bool {
	return n >= 0 && (*es)[n].pat.exactMatch(path)
}

// muxMethods returns the sorted methods of the patterns matching path,
// or path with a slash added (Go's matchingMethods): those Allow lists.
func muxMethods(es ref[[]muxEntry], host ref[string], path ref[string]) []string {
	var ms []string
	slashed := *path + "/"
	trySlash := !strings.HasSuffix(path, &"/")
	for i := range *es {
		e := &(*es)[i]
		if e.pat.method == "" || e.pat.host != "" && e.pat.host != *host {
			continue
		}
		ok, _, _ := e.pat.matchPath(path)
		if !ok && trySlash {
			ok, _, _ = e.pat.matchPath(&slashed)
		}
		if ok && !contains(ms[:], &e.pat.method) {
			ms = append(ms, clone(e.pat.method))
		}
	}
	if contains(ms[:], &"GET") && !contains(ms[:], &"HEAD") {
		ms = append(ms, "HEAD")
	}
	sortStrings(mut(ms))
	return ms
}

// slashRedirect is the URL Go redirects to when path+"/" names a
// subtree: the request's path cleaned, a slash, its query.
func slashRedirect(u ref[url.URL]) string {
	v := url.URL{Path: cleanPath(clone(u.Path)) + "/", RawQuery: clone(u.RawQuery)}
	return v.String()
}

// find is Go's findHandler: the handler, the pattern, the pattern's
// wildcard names and their values, and whether the handler is a
// registered one (not a redirect, 405 or 404: CrossOriginProtection's
// bypass patterns).
func (mux ref[ServeMux]) find(r ref[Request]) (Handler, string, []string, []string, bool) {
	escapedPath := r.URL.EscapedPath()
	host := ""
	path := ""
	redirect := ""
	redirectPattern := ""
	if r.Method == "CONNECT" {
		// CONNECT requests are not canonicalized; a redirect for a
		// subtree uses the URL's host
		host = clone(r.URL.Host)
		path = clone(escapedPath)
	} else {
		host = stripHostPort(&r.Host)
		path = cleanPath(clone(escapedPath))
	}
	g := mux.routes.RLock()
	n, matches := muxMatch(&*g, &host, &r.Method, &path)
	if !muxExact(&*g, n, &path) && path != "" && !strings.HasSuffix(&path, &"/") {
		slashed := path + "/"
		n2, _ := muxMatch(&*g, &host, &r.Method, &slashed)
		if muxExact(&*g, n2, &slashed) {
			redirect = slashRedirect(&*r.URL)
			if r.Method == "CONNECT" {
				redirectPattern = cleanPath(clone(r.URL.Path)) + "/"
			} else {
				redirectPattern = clone((*g)[n2].pat.str)
			}
		}
	}
	if r.Method == "CONNECT" && redirect == "" {
		host = clone(r.Host)
		n, matches = muxMatch(&*g, &host, &r.Method, &path)
	}
	if r.Method != "CONNECT" && redirect == "" && path != escapedPath {
		if n >= 0 {
			redirectPattern = clone((*g)[n].pat.str)
		}
		v := url.URL{Path: clone(path), RawQuery: clone(r.URL.RawQuery)}
		redirect = v.String()
	}
	if redirect != "" {
		g.RUnlock()
		return RedirectHandler(&redirect, StatusTemporaryRedirect), redirectPattern, nil, nil, false
	}
	if n < 0 {
		allow := muxMethods(&*g, &host, &path)
		g.RUnlock()
		if len(allow) > 0 {
			return new(methodNotAllowed{allow: strings.Join(allow[:], &", ")}), "", nil, nil, false
		}
		return NotFoundHandler(), "", nil, nil, false
	}
	e := &(*g)[n]
	h := clone(e.h)
	pattern := clone(e.pat.str)
	names := e.pat.wildNames()
	g.RUnlock()
	return new(sharedHandler{h: h}), pattern, names, matches, true
}

// A Server defines parameters for running an HTTP server. The zero
// value is valid: it serves DefaultServeMux on ":http".
type Server struct {
	Addr    string
	Handler Handler // handler to invoke, DefaultServeMux if nil

	// ConnState specifies an optional callback function that is
	// called when a client connection changes state. See the
	// ConnState type and associated constants for details.
	//
	// GBC: a thread-safe owning closure (0078 decision 3 (C)): the
	// connections call it concurrently, so its captures are moved in
	// and only read. gbc translate wraps a Go literal that changes what
	// it captures in LockedConnState, whose calls are serialized. The
	// hook borrows the connection for the call.
	ConnState *func(sync, c ref[net.Conn], state ConnState)

	// Protocols is the set of protocols accepted by the server.
	// GBC: HTTP/1 is served whatever it says (HTTP/2 is not provided).
	Protocols *Protocols

	state mutex[serverState]
}

type serverState struct {
	closed       bool        // Close or Shutdown was called (Go's inShutdown)
	graceful     bool        // Shutdown was called: connections finish their request
	noKeepAlives bool        // SetKeepAlivesEnabled(false)
	stops        []stopEntry // one per running Serve
	conns        []connEntry
	next         int
	onShutdown   []*func()
}

// stopEntry asks one Serve to close its listener.
type stopEntry struct {
	id int
	ch chan bool
}

// connEntry is a connection being served, with its state and the time
// (Unix seconds) it entered it, as Go's conn.curState.
type connEntry struct {
	id    int
	c     arc[net.Conn]
	state ConnState
	since int64
}

// LockedConnState (GBC) makes a Server.ConnState hook of an owning
// closure that is not thread-safe: each call holds the closure's own
// lock, so the connections' calls are serialized (0078 decision 3 (C)'s
// fallback, which gbc translate writes for such a Go hook and lists in
// -explain). A hook that calls back into itself deadlocks.
func LockedConnState(f *func(c ref[net.Conn], state ConnState)) *func(sync, c ref[net.Conn], state ConnState) {
	m := mutex(f)
	return &func(c ref[net.Conn], state ConnState) {
		g := m.Lock()
		(*g)(c, state)
	}
}

// ListenAndServe listens on s.Addr (":http" if empty) and serves.
func (s ref[Server]) ListenAndServe() error {
	if s.shuttingDown() {
		return ErrServerClosed
	}
	addr := clone(s.Addr)
	if addr == "" {
		addr = ":http"
	}
	ln, err := net.Listen(&"tcp", &addr)
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

func (s ref[Server]) shuttingDown() bool {
	g := s.state.Lock()
	return g.closed
}

// doKeepAlives reports whether a connection may serve another request.
func (s ref[Server]) doKeepAlives() bool {
	g := s.state.Lock()
	return !g.closed && !g.noKeepAlives
}

// Serve accepts connections on l, serving each on its own goroutine
// (0050 decision 8). It returns when Accept fails (ErrServerClosed
// after Close or Shutdown) and its connections' goroutines have ended:
// after Close or a listener error it closes them; after Shutdown they
// finish the request they are serving (Shutdown closes the idle ones).
// l is closed when Serve returns, as in Go; a goroutine scoped to the
// call closes it when Close or Shutdown is called.
func (s ref[Server]) Serve(l net.Listener) error {
	stop := make(chan bool, 1)
	id := 0
	{
		g := s.state.Lock()
		if g.closed {
			return ErrServerClosed
		}
		g.next++
		id = g.next
		g.stops = append(g.stops, stopEntry{id: id, ch: clone(stop)})
	}
	done := make(chan bool, 1)
	ch := make(chan arc[net.Conn], 1)
	var wg sync.WaitGroup
	wg.Go(func() {
		select {
		case <-stop:
			l.Close()
		case <-done:
		}
	})
	for {
		c, err := l.Accept()
		if err != nil {
			done <- true
			if s.stopped(id) {
				return ErrServerClosed
			}
			return err
		}
		ac := arc(c)
		cid, ok := s.track(&ac)
		if !ok {
			ac.Close()
			continue
		}
		s.hook(&ac, StateNew) // before Serve can return, as Go
		ch <- ac
		wg.Go(func() {
			c := <-ch
			s.serveConn(c, cid)
		})
	}
}

// stopped unregisters Serve id and reports whether the server was
// closed. Unless Shutdown is waiting for them, it closes the server's
// connections, so that Serve's wait for their goroutines ends.
func (s ref[Server]) stopped(id int) bool {
	g := s.state.Lock()
	var stops []stopEntry
	for i := range g.stops {
		if g.stops[i].id != id {
			stops = append(stops, take(g.stops[i]))
		}
	}
	g.stops = stops
	if !g.graceful {
		for i := range g.conns {
			g.conns[i].c.Close()
		}
	}
	return g.closed
}

// Close closes the server's listeners and connections; Serve then
// returns ErrServerClosed.
func (s ref[Server]) Close() error {
	g := s.state.Lock()
	g.closed = true
	g.graceful = false
	for i := range g.stops {
		select {
		case g.stops[i].ch <- true:
		default:
		}
	}
	for i := range g.conns {
		g.conns[i].c.Close()
	}
	return nil
}

// Shutdown gracefully shuts down the server without interrupting any
// active connections. Shutdown works by first closing all open
// listeners, then closing all idle connections, and then waiting
// indefinitely for connections to return to idle and then shut down.
// If the provided context expires before the shutdown is complete,
// Shutdown returns the context's error (GBC: and closes the remaining
// connections, so that Serve, which waits for them, returns).
// Otherwise it returns any error returned from closing the Server's
// underlying Listener(s).
//
// When Shutdown is called, Serve and ListenAndServe return
// ErrServerClosed. The functions registered with RegisterOnShutdown
// run, each on its own goroutine. Once Shutdown has been called on a
// server, it may not be reused.
func (s ref[Server]) Shutdown(ctx ref[context.Context]) error {
	var fs []*func()
	{
		g := s.state.Lock()
		g.closed = true
		g.graceful = true
		for i := range g.stops {
			select {
			case g.stops[i].ch <- true:
			default:
			}
		}
		fs = take(g.onShutdown)
	}
	for i := range fs {
		f := take(fs[i])
		go f()
	}
	interval := time.Millisecond
	for {
		if s.closeIdleConns() {
			return nil
		}
		select {
		case <-ctx.Done():
			s.closeConns()
			return ctx.Err()
		case <-time.After(interval):
		}
		interval = interval * 2
		if interval > 500*time.Millisecond {
			interval = 500 * time.Millisecond
		}
	}
}

// RegisterOnShutdown registers a function to call on Shutdown, on a
// goroutine of its own. GBC: f is an owning closure (it moves into the
// server); Shutdown moves it out and calls it once.
func (s ref[Server]) RegisterOnShutdown(f *func()) {
	g := s.state.Lock()
	g.onShutdown = append(g.onShutdown, f)
}

// SetKeepAlivesEnabled controls whether HTTP keep-alives are enabled.
// By default, keep-alives are always enabled. Disabling them closes
// the idle connections, and each later response closes its
// connection.
func (s ref[Server]) SetKeepAlivesEnabled(v bool) {
	{
		g := s.state.Lock()
		g.noKeepAlives = !v
	}
	if !v {
		s.closeIdleConns()
	}
}

// closeIdleConns closes the idle connections (and those that have not
// sent a request in 5 seconds) and reports whether no other
// connection is left, as Go's.
func (s ref[Server]) closeIdleConns() bool {
	g := s.state.Lock()
	quiescent := true
	now := time.Now().Unix()
	var keep []connEntry
	for i := range g.conns {
		st := g.conns[i].state
		if st == StateNew && g.conns[i].since < now-5 {
			st = StateIdle
		}
		if st != StateIdle {
			quiescent = false
			keep = append(keep, take(g.conns[i]))
			continue
		}
		g.conns[i].c.Close()
	}
	g.conns = keep
	return quiescent
}

// closeConns closes every connection.
func (s ref[Server]) closeConns() {
	g := s.state.Lock()
	for i := range g.conns {
		g.conns[i].c.Close()
	}
}

// track registers a connection in StateNew; false if the server is
// closing.
func (s ref[Server]) track(c ref[arc[net.Conn]]) (int, bool) {
	g := s.state.Lock()
	if g.closed {
		return 0, false
	}
	g.next++
	g.conns = append(g.conns, connEntry{id: g.next, c: clone(*c), state: StateNew, since: time.Now().Unix()})
	return g.next, true
}

func (s ref[Server]) untrack(id int) {
	g := s.state.Lock()
	for i := range g.conns {
		if g.conns[i].id == id {
			g.conns = remove(take(g.conns), i)
			return
		}
	}
}

// setState records connection id's new state and calls the ConnState
// hook (outside the server's lock, as Go).
func (s ref[Server]) setState(c ref[arc[net.Conn]], id int, state ConnState) {
	{
		g := s.state.Lock()
		for i := range g.conns {
			if g.conns[i].id == id {
				g.conns[i].state = state
				g.conns[i].since = time.Now().Unix()
			}
		}
	}
	s.hook(c, state)
}

// hook calls the ConnState hook, if any.
func (s ref[Server]) hook(c ref[arc[net.Conn]], state ConnState) {
	if s.ConnState != nil {
		s.ConnState(&**c, state)
	}
}

// closeConn closes connection id and reports StateClosed.
func (s ref[Server]) closeConn(c ref[arc[net.Conn]], id int) {
	c.Close()
	s.untrack(id)
	s.hook(c, StateClosed)
}

// serveConn serves the requests of connection id in order.
func (s ref[Server]) serveConn(ac arc[net.Conn], id int) {
	remote := ac.RemoteAddr().String()
	var cr connReader
	for {
		req, err := readRequest(mut(cr), func(n int) ([]byte, error) {
			p := make([]byte, n)
			k, err := ac.Read(mut(p[:]))
			p = clone(p[:k])
			return p, err
		})
		if err == nil || cr.read > 0 || cr.pos < len(cr.buf) {
			s.setState(&ac, id, StateActive) // bytes of a request were read
		}
		if s.shuttingDown() {
			s.closeConn(&ac, id)
			return
		}
		if err != nil {
			if be, ok := errors.As[*badRequestError](&err); ok {
				writeBadRequest(&*ac, (*be).code, &(*be).what)
			}
			s.closeConn(&ac, id)
			return
		}
		req.RemoteAddr = clone(remote)
		var w response = response{header: make(Header), method: clone(req.Method), state: mutex(responseState{})}
		if s.Handler == nil {
			DefaultServeMux.ServeHTTP(mut(w), mut(*req))
		} else {
			s.Handler.ServeHTTP(mut(w), mut(*req))
		}
		keepAlives := s.doKeepAlives()
		closeAfter := req.Close || !keepAlives
		out := w.finish(req.Close, req.ProtoMajor, req.ProtoMinor, keepAlives)
		if _, err := ac.Write(out[:]); err != nil {
			s.closeConn(&ac, id)
			return
		}
		if closeAfter || w.closeAfter() {
			s.closeConn(&ac, id)
			return
		}
		s.setState(&ac, id, StateIdle)
		if !s.doKeepAlives() {
			// shutting down: Go closes here, after the answer
			s.closeConn(&ac, id)
			return
		}
	}
}

// writeBadRequest answers a request that could not be read, as Go does
// (a status line with an optional detail, repeated as the body).
func writeBadRequest(c ref[net.Conn], code int, what ref[string]) {
	status := strconv.Itoa(code) + " " + StatusText(code)
	if *what != "" {
		status = status + ": " + *what
	}
	body := clone(status)
	if code == StatusNotImplemented {
		body = "Unsupported transfer encoding"
	}
	msg := "HTTP/1.1 " + status + "\r\nContent-Type: text/plain; charset=utf-8\r\nConnection: close\r\n\r\n" + body
	b := []byte(msg)
	c.Write(b[:])
}

// ListenAndServe listens on the TCP network address addr and then
// calls Serve with handler (DefaultServeMux if nil).
func ListenAndServe(addr ref[string], handler Handler) error {
	s := Server{Addr: clone(*addr), Handler: handler}
	return s.ListenAndServe()
}

// Serve accepts incoming HTTP connections on the listener l, serving
// each with handler (DefaultServeMux if nil).
func Serve(l net.Listener, handler Handler) error {
	s := Server{Handler: handler}
	return s.Serve(l)
}

// response is the ResponseWriter the server lends to a handler.
type response struct {
	header Header
	method string
	state  mutex[responseState]
}

type responseState struct {
	status int
	wrote  bool   // header sent (snapshot taken)
	header Header // the header as of WriteHeader or the first Write
	body   []byte
}

func (w mut[response]) Header() mut[Header] { return mut(w.header) }

func (w mut[response]) WriteHeader(code int) {
	if code < 100 || code > 999 {
		panic("invalid WriteHeader code " + strconv.Itoa(code))
	}
	g := w.state.Lock()
	if g.wrote {
		return
	}
	g.wrote = true
	g.status = code
	g.header = w.header.Clone()
}

func (w ref[response]) Write(p view[byte]) (int, error) {
	g := w.state.Lock()
	if !g.wrote {
		g.wrote = true
		g.status = StatusOK
		g.header = w.header.Clone()
	}
	if !bodyAllowedForStatus(g.status) {
		return 0, ErrBodyNotAllowed
	}
	g.body = append(g.body, p...) // a HEAD response's body is measured, not sent
	return len(p), nil
}

// Flush implements [Flusher]: the response is sent when the handler
// returns (0050 decision 7).
func (w ref[response]) Flush() {}

func (w ref[response]) closeAfter() bool {
	g := w.state.Lock()
	conn := g.header.Get(&"Connection")
	return strings.EqualFold(&conn, &"close")
}

// finish returns the response's bytes: status line, header (the
// handler's, sorted, then Date, Content-Length, Content-Type and
// Connection as Go writes them) and body (0050 decision 7).
func (w mut[response]) finish(reqClose bool, major int, minor int, keepAlives bool) []byte {
	g := w.state.Lock()
	if !g.wrote {
		g.wrote = true
		g.status = StatusOK
		g.header = w.header.Clone()
	}
	code := g.status
	proto := "HTTP/1.1 "
	if major == 1 && minor == 0 {
		proto = "HTTP/1.0 "
	}
	b := []byte(proto + strconv.Itoa(code) + " " + statusTextOr(code) + "\r\n")
	skip := []string{"Transfer-Encoding"}
	userConn := g.header.Get(&"Connection")
	if (reqClose || !keepAlives) && (!keepAlives || !hasToken(&userConn, &"close")) || major == 1 && minor == 0 {
		skip = append(skip, "Connection")
	}
	hasCL := g.header.has(&"Content-Length")
	b = appendHeader(b, &g.header, skip[:])
	b = append(b, "Date: "...)
	b = append(b, time.Now().UTC().Format(&TimeFormat)...)
	b = append(b, "\r\n"...)
	allowed := bodyAllowedForStatus(code)
	if !hasCL && allowed && !g.header.has(&"Transfer-Encoding") && (w.method != "HEAD" || len(g.body) > 0) {
		b = append(b, "Content-Length: "...)
		b = append(b, strconv.Itoa(len(g.body))...)
		b = append(b, "\r\n"...)
	}
	ct := ""
	if !g.header.has(&"Content-Type") && allowed && len(g.body) > 0 && !g.header.has(&"Content-Encoding") {
		ct = DetectContentType(g.body[:])
	}
	if ct != "" {
		b = append(b, "Content-Type: "...)
		b = append(b, ct...)
		b = append(b, "\r\n"...)
	}
	conn := ""
	if contains(skip[:], &"Connection") || userConn == "" {
		if (reqClose || !keepAlives) && (major > 1 || major == 1 && minor >= 1) {
			conn = "close" // Go: also when keep-alives are off (SetKeepAlivesEnabled, Shutdown)
		}
		if !reqClose && major == 1 && minor == 0 {
			conn = "keep-alive"
		}
	}
	if conn != "" {
		b = append(b, "Connection: "...)
		b = append(b, conn...)
		b = append(b, "\r\n"...)
	}
	if te := g.header.Get(&"Transfer-Encoding"); te != "" {
		b = append(b, "Transfer-Encoding: "...)
		b = append(b, te...)
		b = append(b, "\r\n"...)
	}
	b = append(b, "\r\n"...)
	te := g.header.Get(&"Transfer-Encoding")
	if w.method != "HEAD" && strings.EqualFold(&te, &"chunked") && allowed {
		// the handler asked for chunked encoding: one chunk
		if len(g.body) > 0 {
			b = append(b, strconv.FormatInt(int64(len(g.body)), 16)...)
			b = append(b, "\r\n"...)
			b = append(b, g.body...)
			b = append(b, "\r\n"...)
		}
		b = append(b, "0\r\n\r\n"...)
	} else if w.method != "HEAD" {
		b = append(b, g.body...)
	}
	return b
}

// remove deletes element i of s.
func remove(s []connEntry, i int) []connEntry {
	var out []connEntry
	for j := range s {
		if j != i {
			out = append(out, take(s[j]))
		}
	}
	return out
}
