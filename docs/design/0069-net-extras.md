# 0069 — Networking extras: netip, textproto, mail, smtp, multipart and the net/http helpers

Status: accepted (delegated by the human, 2026-12-06). Plan:
M75-net-extras. Builds on 0014/0015 (standard library, readers and
writers; the 0015 amendment of 2026-12-05 on stream-holding
constructors), 0050 (net, net/http), 0052 (owning struct fields), 0039
(Send/Sync interfaces), M53/M67 (library packages written in Go,
internal packages).

## Motivation

M34 gave GBC a small `net/http`. The packages around it (address
values, MIME headers, mail parsing, multipart bodies, test servers,
dumps, proxies, cookie jars, CGI) are what Go programs reach for next;
`gbc translate` rejects them today as "not a GBC standard-library
package". Most are plain Go over `bufio` and `net/http`; this document
records the ownership shapes where Go's API shares a stream or a
buffer, and the places where GBC differs.

No new language rule: every shape below is expressed with existing
GBC forms (owned values, `ref[...]`/`mut[...]` borrows with lifetimes,
values behind a `sync.Mutex`, owned interfaces).

## Decisions

1. **`net/netip`: zones are interned, not `unique.Handle`s.** Go's
   `Addr` keeps its address family and IPv6 zone in a
   `unique.Handle[addrDetail]` (`unique` is out of scope, 0064). GBC's
   `Addr` keeps a number: Go's three sentinels (invalid, IPv4, IPv6
   without a zone) and, for a zone, its index in a package-level intern
   table behind a mutex. `Addr`, `AddrPort` and `Prefix` stay plain
   data (copied implicitly, comparable with `==`, usable as map keys)
   and two `Addr`s are equal when Go's are. (T1 first stored the zone
   as a string field, as planned; that made `Addr` a non-plain value
   whose copies out of slices and into map keys needed `//gbc:clone` in
   user code, so the table replaced it.) Interned zones are never
   released, where Go's `unique` drops unused ones.
   `internal/bytealg` calls become `strings` calls.
2. **`net/textproto` readers and writers own their `bufio` value.**
   Go's `NewReader(r *bufio.Reader)` keeps the pointer. A GBC
   `bufio.Reader[a]` is a borrowing struct, and a struct cannot hold a
   reference to a type that itself holds references (M71 T7), so
   `textproto.Reader[a]` owns the `bufio.Reader[a]` it is given (it
   moves in: `textproto.NewReader(bufio.NewReader(conn))`, Go's usual
   form, is unchanged; using the `bufio.Reader` after handing it over
   is "use of moved value"). Likewise `Writer[a]` owns its
   `bufio.Writer[a]`. `MIMEHeader`, `CanonicalMIMEHeaderKey`,
   `TrimString`, `Error`, `ProtocolError` and `Pipeline` are Go's.
   `Conn` owns its connection (an owned `io.ReadWriteCloser`) and reads
   through a buffered reader that owns its source; its methods are
   Go's.
3. **Bodies are read into owned memory where Go would hand out a
   reader over a shared stream** (0050 decision 6): `mail.ReadMessage`'s
   `Message.Body` owns the rest of the input; `multipart.Reader[a]`
   borrows its source (a concrete-pointer constructor, 0015 amendment)
   and `NextPart`/`NextRawPart` read the part's whole body, so a
   `*Part` owns its bytes and is an `io.Reader` (state behind a mutex)
   that outlives the next `NextPart` call. Go streams; GBC holds one
   part (or one message body) in memory at a time.
4. **`multipart.Writer[a]` borrows its stream; part writers buffer.**
   `CreatePart`/`CreateFormFile`/`CreateFormField` return an owned
   `io.Writer` (an interface value cannot hold a borrow); its bytes are
   written to the `Writer`'s stream at the next `CreatePart`,
   `WriteField` or `Close`. The stream receives Go's bytes in Go's
   order; the number and timing of its `Write` calls differ.
   `ReadForm` keeps file parts in memory (Go spills those over
   `maxMemory` to temporary files): the limits and errors are Go's.
5. **`net/http` grows the members these packages use, in Go's shapes**:
   `Cookie`, `SetCookie`, `ParseCookie`, `ParseSetCookie`,
   `Request.Cookie`/`Cookies`/`AddCookie`, `Response.Cookies`,
   `CookieJar` and `Client.Jar`, `ReadRequest`, `ReadResponse`,
   `Request.Write`, `Response.Write`, `Request.WithContext`/`Clone`,
   `Request.MultipartReader`/`ParseMultipartForm`/`FormFile`,
   `MaxBytesReader`, `Flusher` (a no-op on the server's buffered
   response, 0050 decision 7), `RoundTripper` with `Client.Transport`
   and a `Transport` that opens one connection per request (0050
   decision 11). Handlers still borrow the response writer and the
   request (0050 decision 5).
6. **`httptest`.** `ResponseRecorder` implements `http.ResponseWriter`
   (its header-written state behind a mutex, so `Write` stays a shared
   method; `Body` is a `*bytes.Buffer`, which GBC's `bytes` already
   makes writable through a shared borrow). `NewRequest` builds the
   request with `http.ReadRequest`, as Go. `Server` serves on a
   loopback listener from a goroutine that owns an `arc` of the
   `http.Server`; `Close` closes it and waits for the goroutine. No
   TLS (`NewTLSServer`/`StartTLS` fail with GBC's no-TLS error, 0050).
7. **`httputil`.** Dumps and the chunked reader/writer are Go's
   (`NewChunkedReader`/`NewChunkedWriter` return interfaces, so they
   own their stream: 0015 amendment). `ReverseProxy` forwards each
   request through its `Transport` (default: a new connection per
   request), with `Rewrite`/`Director`/`ModifyResponse`/
   `ErrorHandler` as owning function fields called under the proxy's
   lock where they are closures (0050 decision 8). **Amended (T8,
   2026-12-06):** the lock cannot be had: Go input assigns the fields
   directly (`p.ModifyResponse = f`), so they cannot live inside a
   `mutex`, and a `ref` receiver (a `Handler` is shared) cannot call an
   owning closure; the fields are not provided until thread-safe owning
   closures (0048's unresolved question) or a translator rule that
   locks closure fields exist (decision needed, progress).
   **Amended (2026-12-06, approved under the human's delegation by the
   coordinator): option (b), scoped narrowly.** The library declares
   these fields, and `httptrace.ClientTrace`'s hooks, as
   **lock-guarded closures**: `Director mutex[*func(req
   mut[http.Request])]`, an owning closure behind the field's own lock.
   A call takes that lock, so it is exclusive (as `HandleFunc`'s
   routes, `mutex[*func(...)]` in 0050); `ServeHTTP` keeps its shared
   receiver. The translator rewrites Go's uses of exactly these fields
   (a table in `internal/translate/lockedfuncs.go`, checked against the
   library's summaries): `p.Director = f` → `*p.Director.Lock() = f`,
   `&ReverseProxy{Director: f}` → `Director: mutex(f)`, `p.Director(r)`
   → `(*p.Director.Lock())(mut(*r))`, `p.Director == nil` →
   `(*p.Director.Lock()) == nil`, and Go's wrap pattern `orig :=
   p.Director` followed by an assignment of `p.Director` in the same
   function → `orig := take(*p.Director.Lock())` (the old closure moves
   into the new one); any other copy of the field is rejected. A
   function literal stored in such a field gets the closure's parameter
   modes. Captures follow the rules of every owning closure (moved into
   its environment and Send, as a `HandleFunc` closure's): no rule is
   loosened. Costs, documented: calls of one field are serialized (a
   slow `Director` serializes proxying through that proxy); a hook that
   uses the field it is stored in would wait for its own lock — the
   translator rejects such a use inside the literal ("... would wait for
   itself (deadlock)"); a re-entry through another path (a helper
   calling the field) deadlocks at run time.
   `NewSingleHostReverseProxy` sets `Director` to a closure owning its
   target, as Go; errors go to `ErrorHandler`, or are logged and
   answered 502; the response body
   is buffered, not streamed (`FlushInterval` is accepted and
   ignored); protocol upgrades (`101 Switching Protocols`) are not
   proxied. Go's deprecated `ClientConn`/`ServerConn` are not provided.
8. **`cookiejar`, `httptrace`, `cgi`, `fcgi`** are Go's code with the
   edits recorded in each package comment: the jar's entries behind its
   mutex; `httptrace.ClientTrace` hooks are owning function fields, and
   `compose` is written out per field (Go uses `reflect`): a composed hook calls the new one, then looks the older trace up in a handle of the parent context and calls its hook, with copied arguments (errors as `errors.New` of the message, a connection as a snapshot of its addresses); `ContextClientTrace` is unsupported (it returns a pointer into the context) and GBC code uses `VisitClientTrace(ctx, f)` (amended 2026-12-06, T10); GBC's client
   calls `GetConn`, `GotConn`, `ConnectStart`, `ConnectDone`,
   `WroteHeaders`, `WroteRequest` and `GotFirstResponseByte`, not the
   DNS, TLS, `Got100Continue` or `Wait100Continue` hooks (no resolver,
   TLS or `Expect`). `cgi.Handler` runs the child with `os/exec`;
   `fcgi.Serve` serves each connection on its own goroutine and keeps
   one request in flight per connection where Go multiplexes (records
   are read in order; a web server that multiplexes still gets every
   answer). T12: a request's handler runs once its stdin stream has
   ended, with the body in memory, and its response is sent when the
   handler returns; `Serve` needs a listener.
9. **Connection reuse and request cancellation are not added.** M34's
   client opens one connection per request and its server never
   cancels a request (`Request.Context` is `context.Background()`).
   `httptest.Server` and `ReverseProxy` work without either: a test
   server's clients connect per request; a proxy forwards per request.
   A keep-alive pool and cancellation need the epoll poller and
   deadlines 0050 leaves unresolved; they stay a follow-up
   (docs/limitations.md), queued by no plan here.

## Accepted examples

```go
// netip values compare and key maps by value, zones included
a := netip.MustParseAddr("fe80::1%eth0")
b := netip.MustParseAddr("fe80::1%eth0")
seen := map[netip.Addr]bool{a: true}
fmt.Println(a == b, seen[b]) // true true

// textproto over a buffered reader handed over whole
tp := textproto.NewReader(bufio.NewReader(strings.NewReader(msg)))
hdr, err := tp.ReadMIMEHeader()

// a multipart body read part by part; each part keeps its bytes
mr := multipart.NewReader(body, boundary)
for {
	p, err := mr.NextPart()
	if err == io.EOF {
		break
	}
	data, _ := io.ReadAll(p)
	fmt.Println(p.FormName(), string(data))
}

// a handler tested with a recorder
rec := httptest.NewRecorder()
hello(rec, httptest.NewRequest("GET", "/hello", nil))
fmt.Println(rec.Code, rec.Body.String())
```

## Rejected examples

```go
br := bufio.NewReader(conn)
tp := textproto.NewReader(br)
br.ReadString('\n') // rejected: use of moved value br (tp owns it)
```

```go
mw := multipart.NewWriter(&buf)
mw.WriteField("a", "1")
saved := buf // rejected: cannot move out of buf because it is borrowed (by mw, until its last use)
mw.Close()
```

A handler that keeps the recorder or the request (stores it in a
global, captures it in a goroutine) is rejected as in 0050.

```go
p := httputil.NewSingleHostReverseProxy(target)
p.Director = func(r *http.Request) {
	p.Director(r) // rejected: p.Director is used inside the closure stored in it (deadlock)
}
d := p.Director // rejected unless p.Director is assigned afterwards (the wrap pattern)
hooks = append(hooks, d)
```

A closure stored in such a field that captures a borrowed value or
a non-thread-safe handle is rejected as every owning closure stored
for a server is (0004, 0050).

## Ownership invariants

* No value of these packages borrows a connection or stream except
  the explicitly borrowing structs (`multipart.Reader[a]`,
  `multipart.Writer[a]`, `textproto.Reader[a]`/`Writer[a]` through the
  `bufio` value they own), whose lifetimes the checker tracks.
* Values handed out across calls (`*Part`, `*mail.Message`,
  `*http.Response`, part writers) own their bytes.
* Shared mutable state reachable from several goroutines (the cookie
  jar, `textproto.Pipeline`, the recorder's header state, the test
  server's connection set) is behind a mutex.

## Compatibility impact

New packages and new `net/http` members only; no existing program
changes meaning. Differences from Go (docs/limitations.md): netip
zones interned for the program's life; owned `bufio` values in textproto; bodies
and parts held in memory; multipart part writers flushed at the next
part; no TLS test servers; no connection reuse or cancellation in the
proxy; the httptrace hooks GBC's client can call; fcgi one request at a
time per connection.

## Tests

Differential tests against Go for each package (parsing, formatting,
errors, round trips; servers on loopback with addresses passed over
channels, never fixed sleeps); fuzz targets for `netip` parsing and
`textproto`/`multipart` readers against Go; compile-fail fixtures for
the rejected examples; gocompat run fixtures; `make sanitize`, and
`make tsan` for the servers, the jar and the pipeline.

## Unresolved questions

* Streaming parts and bodies (a `Part[a]` borrowing the reader) once a
  struct may hold a reference to a borrowing struct.
* A keep-alive client pool, request cancellation and `Flusher` that
  flushes (the epoll poller of 0050's unresolved questions).
