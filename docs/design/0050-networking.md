# 0050 — Networking: `net`, `net/url` and a minimal `net/http`

Status: implemented (M34, 2026-12-05; accepted under the human's
delegation, 2026-12-05). Builds on 0014/0015
(stdlib, I/O), 0017 (scheduler, blocking system calls), 0036 (blocking
calls hand the processor over), 0010/0011 (goroutines, Send and Sync),
0004 (closures), 0005/0051 (interfaces, borrowed interfaces), 0040 and
M53 (standard library written in Go under `stdlib/gosrc`), 0037
amendment (packages lowered by `stdlib/lower`). Plan: M34.

## Motivation

GBC programs cannot do any networking: the standard library has no
`net`, user code cannot make system calls, and `gbc translate` rejects
`import "net/http"` ("it is not a GBC standard-library package"). Go by
Example's http-server, http-client, tcp-server and url-parsing need
`net`, `net/url` and `net/http`; a small HTTP server
(`http.HandleFunc` + `ListenAndServe`) is the most common Go program
shape after command-line tools.

Go's own `net/http` cannot be translated: ~30 000 lines importing
`reflect`, `unsafe`, `syscall`, `crypto/tls`, `context`,
`mime/multipart` and HTTP/2, joined to the runtime by `go:linkname`;
its object graph (conn, server and response pointing at each other, a
background read goroutine sharing the connection with the handler) is
shared mutable state across goroutines. This proposal writes a subset
in translator-friendly Go with single owners.

## Decisions

1. **Where the code lives.** `net`, `net/url` and `net/http` are
   standard-library packages written in Go under `stdlib/gosrc`, lowered
   by `go run ./stdlib/lower` (M53) and checked by `TestLoweredCurrent`;
   the translator's standard packages (`stdsig.go`) list them, so
   importers read their signatures from the lowered sources (M49). The
   system-call externs and the parts Go cannot spell (function types
   with borrowed parameters, interface methods returning borrows, `arc`
   and `mutex` handles) are GBC in `//go:build gbc` files with `!gbc`
   Go twins (stubs that let `go vet` check the package). The public API
   uses Go's names and signatures under 0014's borrowing conventions.
   This supersedes the M34 draft's "translate once, hand-polish" route.
2. **Scope.** `net`: TCP over IPv4 and IPv6 (`Listen`, `Dial`,
   `Listener.Accept`/`Close`/`Addr`, `Conn` with `Read`, `Write`,
   `Close`, `LocalAddr`, `RemoteAddr`; `TCPAddr`, `IP`,
   `SplitHostPort`, `JoinHostPort`, `ParseIP`, `ErrClosed`,
   `*OpError`). Host names: numeric addresses, `localhost` and the
   empty host only (no DNS resolver). No UDP, Unix sockets or
   deadlines. `net/url`: `Parse`, `URL` (fields, `String`, `Query`,
   `Hostname`, `Port`, `User`), `Userinfo`, `Values`, `ParseQuery`,
   `QueryEscape`/`QueryUnescape`, `PathEscape`/`PathUnescape`.
   `net/http`: HTTP/1.1 server and client without TLS (below). Not
   provided: TLS (`https` URLs fail with Go's `unsupported protocol
   scheme` error), HTTP/2, gzip, cookies, multipart forms, `httptest`,
   proxies, redirects beyond what Go by Example needs (none), Go 1.22
   method and wildcard patterns.
3. **Blocking without a network poller.** Sockets are blocking; every
   call that can wait (`accept`, `connect`, `read`, `write` on a socket)
   hands the worker's processor over (`gbc_entersyscall`, 0017/0036
   decision 4), so a goroutine waiting on a connection holds an OS
   thread but no processor (at most 10 000 threads). An epoll poller is
   left to a later plan: correctness first; the handoff already keeps
   other goroutines running. A goroutine waiting in a network call is in
   a system call, so it is never reported as deadlocked; at exit it
   counts as blocked (the exit path does not wait for it, and the leak
   check is skipped with the existing "still blocked" message).
4. **Owned descriptors; `Close` through a shared borrow.** A
   `*TCPConn` or `*TCPListener` owns its descriptor, released (`close`)
   when the value is destroyed. `Read`, `Write`, `Accept` and `Close`
   take a shared receiver (Rust's `&TcpStream`): `Close` marks the
   socket closed and calls `shutdown`, which wakes a goroutine blocked
   in `accept` or `read` on it, but the descriptor number stays
   reserved until the destructor, so no concurrent call can reach a
   reused descriptor. Operations after `Close` fail with
   `net.ErrClosed` ("use of closed network connection"). The types are
   Send and Sync (an atomic flag and an immutable descriptor), so a
   `net.Conn` may move to a goroutine and be shared by scoped ones.
5. **Handlers borrow the request and the response writer.**
   `Handler.ServeHTTP(w ResponseWriter, r *Request)` lowers to
   `ServeHTTP(w mut[ResponseWriter], r mut[Request])`, and a handler
   function to `func(w mut[ResponseWriter], r mut[Request])`: the
   connection's goroutine owns both and lends them for the call, so the
   borrow checker rejects a handler that keeps either one (stores it in
   a global or a field, sends it, captures it in a goroutine). Handlers
   may move owned parts out (`take(r.Header)`) or clone them.
6. **The request body is read before the handler runs.** The server
   reads the whole body (`Content-Length` or chunked) into an owned
   buffer; `r.Body` is an owned `io.ReadCloser` over it. Nothing in a
   `Request` borrows the connection's buffer, so no lifetime ties the
   request to the connection, and a body cannot outlive its data.
   Bodies over 10 MiB are refused with `413 Request Entity Too Large`.
   Streaming bodies would need a borrowing `Request[a]`, which Go's
   API cannot express (an `io.ReadCloser` field is an owned
   interface); recorded as an unresolved question.
7. **Responses are buffered.** `ResponseWriter.Write` appends to the
   response's buffer; when the handler returns, the server writes the
   status line, the headers and the body with `Content-Length` (unless
   the handler set `Transfer-Encoding` or `Content-Length` itself), a
   sniffed `Content-Type` when none is set (Go's
   `DetectContentType`), and `Date`. Go switches to chunked encoding
   after 2 KiB of unflushed output; GBC sends the same body with a
   length (a client sees the same data). `Flusher` is not provided.
8. **Concurrency of handlers.** One goroutine per connection (keep-alive:
   requests on a connection are served in order). A `Handler` value is
   an owned interface (Send and Sync, 0039) shared by the connection
   goroutines through `arc`, and `ServeHTTP` is a shared method, so a
   type implementing it with a shared receiver runs concurrently, and
   one whose `ServeHTTP` writes its receiver (a mutating method, which
   would race in Go too) does not implement `Handler`. Functions
   registered with `HandleFunc` are owning closures (`*func`), whose
   call is an exclusive use (0004): each route keeps its function in an
   `arc[mutex[*func(...)]]`, and calls of one route's function are
   serialized (different routes run concurrently). This is sound
   without new semantics; M58's thread-safe function types would let a
   function that only reads Sync captures (named functions included)
   run unlocked. A handler that calls back into its own route on the
   same server (a request to itself) deadlocks; documented.
9. **The default mux and package state.** `DefaultServeMux` is a
   read-only package-level `*ServeMux` whose route table has interior
   mutability (an `rwmutex`), so `http.HandleFunc` registers through a
   shared borrow and connection goroutines read it without moving it.
   `http.ListenAndServe(addr, nil)` serves it.
10. **Matching.** Patterns are Go's pre-1.22 forms plus an optional
    method: `"/path"` matches exactly, `"/dir/"` matches the subtree
    (longest pattern wins), `"/"` is the fallback, `"GET /path"`
    restricts the method (405 otherwise). A request for `/dir` when only
    `/dir/` is registered is redirected (307 Temporary Redirect, as Go
    1.22+'s mux; 301 before). Host patterns,
    `{name}` wildcards and `PathValue` are not provided. (Amended by
    0078 decision 14, M99 T7: Go 1.22's patterns, precedence, conflicts,
    405s and redirects, `PathValue`/`SetPathValue`.)
11. **Client.** `http.Get`, `http.Head`, `http.Post`,
    `http.NewRequest`, `Client.Do`/`Get` and `DefaultClient` open one
    connection per request, send it (with Go's `User-Agent:
    Go-http-client/1.1`), read the whole response, and close the
    connection; `Response.Body` is an owned `io.ReadCloser` over the
    body. No keep-alive pool, redirects, cookies, timeouts or
    compression (no `Accept-Encoding: gzip` is sent).
12. **Headers.** `Header` is `map[string][]string` with Go's methods;
    keys are canonicalized as Go's `textproto.CanonicalMIMEHeaderKey`
    (`http.CanonicalHeaderKey`). GBC maps iterate in insertion order
    (Go's at random): a handler ranging over `r.Header` sees the
    request's order; tests sort.
13. **Errors.** `*net.OpError` (`Op`, `Net`, `Source`, `Addr`, `Err`)
    with Go's text (`dial tcp 127.0.0.1:1: connect: connection
    refused`); `Err` is a `*os.SyscallError`-like value whose text is
    `"<call>: <errno text>"`; `errors.Is(err, net.ErrClosed)` and
    `io.EOF` work. `http.ErrServerClosed` is returned by `Serve` when its
    listener is closed. `*url.Error` (`Op`, `URL`, `Err`) wraps client
    errors, as in Go (`Get "http://...": ...`).

## Accepted examples

Go by Example's http-server, unchanged:

```go
func hello(w http.ResponseWriter, req *http.Request) {
	fmt.Fprintf(w, "hello\n")
}

func headers(w http.ResponseWriter, req *http.Request) {
	for name, headers := range req.Header {
		for _, h := range headers {
			fmt.Fprintf(w, "%v: %v\n", name, h)
		}
	}
}

func main() {
	http.HandleFunc("/hello", hello)
	http.HandleFunc("/headers", headers)
	http.ListenAndServe(":8090", nil)
}
```

A server and a client in one program, shut down cleanly (the server
is borrowed by a scoped goroutine that owns the listener; `Close`
through a shared borrow makes `Serve` return `ErrServerClosed`; as
implemented in T3, see the notes below):

```go
srv := &http.Server{Handler: mux}
ready := make(chan string)
var wg sync.WaitGroup
wg.Go(func() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		close(ready)
		return
	}
	ready <- ln.Addr().String()
	srv.Serve(ln) // ErrServerClosed after srv.Close()
})
resp, err := http.Get("http://" + <-ready + "/hello")
...
srv.Close()
wg.Wait()
```

A handler with state shared by every connection, made thread-safe with
a guarded mutex (a `Handler` type with a shared receiver):

```go
type counter struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func (c *counter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.n++
	n := c.n
	c.mu.Unlock()
	fmt.Fprintln(w, n)
}
```

## Rejected examples

```go
var last *http.Request

func keep(w http.ResponseWriter, r *http.Request) {
	last = r // rejected: r is borrowed for the call (a package-level
	         // variable cannot hold a borrow)
}

func late(w http.ResponseWriter, r *http.Request) {
	go func() { fmt.Fprintln(w, "late") }() // rejected: the goroutine
	                                         // captures the borrowed w
}
```

A `Handler` whose `ServeHTTP` writes its receiver without a lock
(`c.n++` on a pointer receiver) does not implement `http.Handler` (its
method is mutating; `Handler.ServeHTTP` is shared): in Go it is a data
race between connections.

## Ownership invariants

* Each socket descriptor has exactly one owner (`*TCPConn`,
  `*TCPListener`), and is closed exactly once, by its destructor;
  `Close` only shuts the socket down, so a descriptor number is never
  reused while any borrow of its owner is alive.
* The connection goroutine owns the connection, the request and the
  response; the handler receives borrows that end with its call.
* Handler values reach connection goroutines only as `arc` clones of a
  Send and Sync owned interface; handler functions only behind a mutex.
* No request or response value borrows from a connection buffer.

## Compatibility impact

New packages only; no existing program changes meaning. Programs using
the subset build with `gbc build` after `gbc translate` (or directly,
in Go-source mode). Differences from Go, all in `docs/limitations.md`:
no TLS/HTTP/2/compression; fully buffered request and response bodies;
`HandleFunc` handlers of one route run one at a time (since M99 T3
only those that are not thread-safe: 0078 decision 3 (C)); `Close` releases
the descriptor at destruction; no DNS (numeric hosts and `localhost`);
no deadlines; no network poller (a thread per blocked connection).

## Tests

* Differential tests (one Go program run by Go and by GBC with the leak
  check, `internal/driver`): a TCP echo server and clients on loopback;
  HTTP server and client in one program (routes, 404, 405, redirects,
  `http.Error`, headers sorted, query strings, POST bodies with
  `Content-Length` and chunked encoding, keep-alive, `Handler` types,
  concurrent clients); `net/url` parsing and escaping.
* Fail fixtures: a handler keeping `r` or `w`; a goroutine capturing
  `w`; a mutating `ServeHTTP`; a `net.Conn` used after it moved to a
  goroutine.
* `make tsan` and `make sanitize` on the networking tests.
* A fuzz target for the request parser (seed corpus in `make check`).
* Go by Example: http-server and tcp-server run as servers by the
  harness (it connects, sends requests and compares the responses);
  http-client compiles (it needs the network and TLS, so it is not
  run); url-parsing runs.
* A benchmark of requests per second (hello handler, keep-alive,
  loopback) against Go, recorded in `docs/performance.md`.

## Unresolved questions

* An epoll network poller (a goroutine waiting on a socket would hold
  no thread), with deadlines and server timeouts; a later plan.
* Streaming request and response bodies (`Request[a]` borrowing the
  connection's reader; `Flusher`).
* Unlocked `HandleFunc` handlers once M58 marks function types
  thread-safe. Done in M99 T3: `HandlerFunc` is a thread-safe owning
  closure `*func(sync, ...)` (0078 decision 3 (C)); a handler that is
  not thread-safe keeps this lock through `LockedHandlerFunc`.
* DNS resolution (libc's `getaddrinfo` blocks; it would run with the
  handoff).

## Implementation notes (M34)

* **T1 (`net`).** Go in `stdlib/gosrc/net` (`net.go`, `ip.go`), externs
  in `extern_gbc.go` and `runtime/gbc_std.h` (`socket`, `bind`, `listen`,
  `accept4`, `connect`, `send` with `MSG_NOSIGNAL` so a write to a closed
  peer returns `EPIPE` instead of raising SIGPIPE, `shutdown`,
  `getsockname`/`getpeername`). Every waiting call wraps
  `gbc_entersyscall` and counts in `gbc_nnetwait` (runtime/gbc_rt.h),
  which `gbc_quiesce` and `gbc_drop_globals` add to the blocked
  goroutines (`TestSchedNetExit`). Listeners set `SO_REUSEADDR`; an empty
  host with `tcp` listens on a dual-stack `::` socket when IPv6 exists
  (`[::]:port`, as Go), and accepted IPv4 peers print as IPv4. `IP`'s
  helpers are functions of `[]byte` rather than methods (an `IP`
  parameter lowers to a byte view, which has no methods). A translator
  mapping (0016) was needed for `defer conn.Close()`: GBC cannot defer a
  call through an interface, so `defer x.M()` (constant arguments, `x` a
  local never changed afterwards, a field path allowed, not in a loop)
  runs as a deferred literal, as M40 did for package-level functions.
* **T2 (`net/url`).** Go 1.26's `url.go` adapted: host validation
  without `net/netip`; the nil-receiver checks of `*Userinfo` and
  `*URL` methods are dropped (a GBC receiver is never nil).
* **T3 (server).** Go files (`header.go`, `request.go`, `sniff.go`,
  `helpers.go`, Go's `status.go` and `method.go`) and one GBC file,
  `server_gbc.go` (`ResponseWriter`, `Handler`, `ServeMux`, `Server`,
  `Error`, `Redirect`, the response). `Server.Serve` takes the listener
  as Go does and keeps it in its frame: a goroutine scoped to the call
  (`wg.Go`) waits for `Close`'s signal and closes it, and each accepted
  connection is handed to a scoped goroutine through a channel, so
  connection goroutines borrow the server (its `Handler` is shared, not
  cloned). When `Accept` fails, `Serve` closes the server's connections
  and waits for their goroutines before returning (Go leaves them
  running); `Close` closes listeners and connections, as Go's. Header
  order on the wire is Go's: the handler's header sorted, then `Date`,
  `Content-Length`, a sniffed `Content-Type`, `Connection` and
  `Transfer-Encoding` (a handler that sets `Transfer-Encoding: chunked`
  gets its buffered body as one chunk). Malformed requests get Go's
  answers (400 with Go's detail where Go gives one, 431, 505, 501 for
  an unknown transfer encoding); bodies over 10 MiB get 413 (Go has no
  default limit). A request with HTTP/1.0 is answered with HTTP/1.0, as
  Go does. Translator (0016): a named function passed to `HandleFunc`
  gets the library's borrowed parameter modes itself (an adapter would
  have to copy the writer and request) when every value use of it is
  an argument of a library call, as 0048's func specs give a program
  function a spec's modes (`callbacks.go` `pinLibraryCallback`); a
  function also used as a value elsewhere keeps Go's owned modes and is
  rejected as a handler (0048 decision 2), and a method `ServeHTTP(w
  http.ResponseWriter, r *http.Request)` gets `mut` parameters so the
  type implements `Handler`; `*net/http.Request` and the other
  library types handed out as pointers stay boxes in user code.
* **T4 (client).** Go in `client.go`: `NewRequest` reads its body into
  memory; `Client.Do` dials, writes the request (`Host`, `User-Agent:
  Go-http-client/1.1`, `Content-Length`, the header sorted; no
  `Accept-Encoding`), reads the whole response (`Content-Length`,
  chunked or until the connection closes) and closes the connection;
  errors are `*url.Error` values with Go's `Op` (`Get`, `Post`, ...).
  `Client.Timeout` is accepted and ignored.
* **T5.** `FuzzHTTPRequest` (internal/driver) sends arbitrary bytes to a
  GBC server and checks that every answer starts with a status line and
  that the server still answers a valid request; Go by Example's
  tcp-server, http-server and context run as servers in the harness,
  url-parsing runs, http-client compiles (`network`). `Request.Context`
  (context, which this design did not list) returns
  `context.Background()`: GBC's server never cancels a request. A
  requests-per-second benchmark is in docs/performance.md.

## Amendment (M75 T6, 2026-12-06): members for the helper packages

Accepted under the human's delegation with docs/design/0069-net-extras.md
(decision 5). `net/http` gains, in Go's shapes and mostly Go's code:

* **Cookies** (`cookie.go`, Go's): `Cookie`, `SameSite`, `ParseCookie`,
  `ParseSetCookie`, `Cookie.String`/`Valid`, `SetCookie` (in
  `server_gbc.go`: it takes the borrowed `ResponseWriter`),
  `Request.Cookie`/`Cookies`/`CookiesNamed`/`AddCookie`,
  `Response.Cookies`, `ErrNoCookie`. GODEBUG `httpcookiemaxnum` is not
  read (Go's default limit of 3000 applies). `*Cookie` stays a box in
  user code (translator `stdBoxed`).
* **Client hooks**: `CookieJar` and `Client.Jar` (the jar's cookies are
  added before the request is sent and the response's cookies stored
  after it, as Go's `send`), `RoundTripper`, `Client.Transport`,
  `Transport` (no fields; one connection per request, decision 11) and
  `DefaultTransport`. `RoundTrip` borrows the request.
* **Wire format**: `ReadRequest` and `ReadResponse` read from a
  `*bufio.Reader` without reading past the message (the rest stays in
  the reader, so pipelined messages can be read in turn); the body is
  read into memory, and an error inside the body (a short body, a bad
  chunk) is returned by the body's `Read` after the bytes that arrived,
  as Go's lazily read body does (the client's responses get the same).
  `ReadRequest` keeps Go's error texts and drops `Host` from the header.
  `ReadResponse`'s request must not be nil (a borrowed `*Request`;
  `Response` has no `Request` field). `Request.Write` writes Go's bytes
  (request line, `Host`, `User-Agent`, `Connection: close` when `Close`,
  `Content-Length`, the header sorted, the body); the client now writes
  the same (`User-Agent` right after `Host`, as Go's transport).
  `Response.Write` writes Go's bytes for a body of known length, for an
  unknown one (`ContentLength` -1, or 0 with a non-empty body: Go's
  probe) and for a length mismatch (Go's error after the bytes).
  `Request.Trailer`/`Response.Trailer` hold a chunked body's trailer
  (before M75 the trailer was added to the header). `Response.ProtoAtLeast`.
* **Requests**: `Request.WithContext`/`Clone` copy the request (header,
  URL, forms) with the new context; the body moves to the copy (Go
  shares the reader: GBC's original reads as empty afterwards), and
  `Context` returns that context. `ParseMultipartForm`, `FormFile`
  (returns a copy of the form's `*FileHeader`), `MultipartForm`,
  `MultipartReader` (GBC syntax: the `multipart.Reader` borrows the
  request), `ErrNotMultipart`/`ErrMissingBoundary` (`errors.New`
  sentinels instead of `*ProtocolError`, so they keep their identity),
  `ErrMissingFile`, `ProtocolError`; `FormValue`/`PostFormValue` parse
  multipart forms as Go's do. Files stay in memory (0069 decision 4).
* **Server helpers**: `MaxBytesReader` (the writer is borrowed for the
  call and not kept; GBC's server already answers from a buffered
  response), `MaxBytesError`, `Flusher` (`response.Flush` does nothing:
  the response is sent when the handler returns, decision 7).

Not added: connection reuse, request cancellation and timeouts (0069
decision 9), `Transport`'s fields, `Request.Response`, declared
trailers (`Trailer` header keys before the body).

## Amendment (M99 T6, 2026-12-11): file serving

Go's `fs.go` (0078 decision 5): `FileSystem`, `File`, `Dir`, `FS`,
`FileServer`, `FileServerFS`, `ServeFile`, `ServeFileFS`, `ServeContent`
(single and multipart byte ranges, `If-Match`, `If-Unmodified-Since`,
`If-None-Match`, `If-Modified-Since`, `If-Range`, directory listings,
`index.html` and trailing-slash redirects) and `ParseTime`. Decision 7
holds: the file's bytes are read into the buffered response, and a
multi-range body is built before it is sent (Go streams it from a
goroutine through an `io.Pipe`), so its `Content-Length` is its
length. `ServeContent` borrows its `io.ReadSeeker` (GBC's `io.Seeker`
is new with this amendment: a shared receiver, as `Read`'s) and
`ServeFileFS` its `fs.FS` for the call; a `FileServer` owns its
`FileSystem` and calls its `Open` from every connection at once.

## Amendment (M99 T8, 2026-12-11): server lifecycle

0078 decision 14. `Server.Shutdown(ctx ref[context.Context])` marks the
server closed, signals each running `Serve` to close its listener,
starts the `RegisterOnShutdown` functions (owning closures `*func()`,
moved out of the server and each called once on a goroutine of its
own) and polls as Go's does (1 ms doubling to 500 ms): idle
connections, and those that have sent nothing for 5 seconds, are
closed (`shutdown` of the socket wakes their reader); it returns nil
when no other connection is left, or `ctx.Err()` when `ctx` is done
first, after closing the remaining connections (Go leaves them open;
here `Serve` waits for their goroutines, so it would wait for a
handler that never returns). The T3 rule above changes: when `Accept`
fails after `Shutdown`, `Serve` does not close the connections but
waits for them to finish their request; after `Close` or a listener
error it still closes them. A connection whose request was read after
the shutdown began is closed unanswered, and one that answers after it
sends `Connection: close` and closes, as Go's (`doKeepAlives`).
`SetKeepAlivesEnabled(false)` closes the idle connections and makes
each response close its connection (HTTP/1.0 keep-alive requests keep
Go's `Connection: keep-alive` answer, then close).

Each tracked connection records its `ConnState` and the time it
entered it, under the server's lock (Go's `curState`); the
`Server.ConnState` hook is called outside the lock, in Go's order
(`StateNew` from `Serve`'s goroutine before the connection's goroutine
starts, `StateActive` once bytes of a request were read, `StateIdle`
after a kept-alive response, `StateClosed`; `StateHijacked` never, as
there is no `Hijacker`). The hook is a thread-safe owning closure
`*func(sync, c ref[net.Conn], state ConnState)` (0078 decision 3 (C)),
borrowing the connection for the call; a Go literal that changes what
it captures becomes `http.LockedConnState(&func...)`, called under its
own lock. `Protocols`, `PushOptions` and `Pusher` are Go's (`lifecycle.go`).

## Amendment (M99 T9, 2026-12-11): proxies, file transports, helpers

0078's T9 note. `Transport` gains `Proxy *func(sync, req ref[Request])
(*url.URL, error)`: for an http request it names the proxy; the client
connects to the proxy (default port by scheme), writes the absolute URL
in the request line and adds `Proxy-Authorization` (Basic) from the
proxy URL's user, after the request's own header, as Go's transport
does; a dial failure is `proxyconnect tcp: ...`; a proxy scheme other
than http is an error. A `Client` without a `Transport` (and
`DefaultTransport`) use `ProxyFromEnvironment`, which reads
HTTP_PROXY/HTTPS_PROXY/NO_PROXY/REQUEST_METHOD once (a package-level
`mutex` cache) through a lowered port of x/net's httpproxy (localhost
and loopback addresses never proxied). `RegisterProtocol(scheme, rt)`
keeps `arc[RoundTripper]`s that `RoundTrip` consults first
(`ErrSkipAltProtocol` falls back); `NewFileTransport(fs)` answers with
a `fileHandler` run on the caller's goroutine into a buffering
`ResponseWriter` (Go's `populateResponse`: HTTP/1.0, `Close`,
`ContentLength` -1 with content, 500 when the handler writes nothing).
`ServeMux.find` reports whether the handler is a registered route, so
`CrossOriginProtection`'s bypass mux exempts only direct matches.

## Amendment (M99 close-out, 2026-12-11)

`http.CloseNotifier` is out of scope by design (0064's table, 0078):
the server reads the whole request before the handler runs (decision 7)
and does not watch the connection while it runs, so a close
notification could never fire; use `Request.Context`. `SyscallConn` of
`TCPConn` and `TCPListener` is out of scope too (use the typed
methods); M101-net-io adds deadlines, `Hijacker` and the other
connection types, whose `SyscallConn` and `UnixConn.ReadMsgUnix`/
`WriteMsgUnix` are already registered as out of scope.
