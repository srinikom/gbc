---
id: M34-networking
title: Networking and a minimal net/http
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 11
summary: net (TCP sockets over the blocking-call handoff), net/url and a minimal HTTP/1.1 net/http server and client, written in Go under stdlib/gosrc (0050), so Go by Example's http-server, tcp-server and url-parsing run and ordinary Go HTTP programs build
---

# M34: Networking and a minimal `net/http`

Approved 2026-12-05 under the human's delegation (planning approval for
the queue delegated to the plan agent, 2026-12-05): design in
[0050-networking](../../docs/design/0050-networking.md), tasks in
[M34-networking.tasks.yaml](M34-networking.tasks.yaml). The sections
below the "Decided" one are the draft's history.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** net (TCP listen/dial/accept with the blocking-syscall handoff, exit accounting) (T1); net/url from Go's source (T2); net/http server, one goroutine per connection, handlers borrowing writer and request (T3); net/http client, one connection per request (T4); FuzzHTTPRequest, benchmark, docs (T5). Design 0050.
- **Results:** differential tests against Go 1.26 over loopback (server and client), tsan and sanitize green; Go by Example url-parsing ok, tcp-server, http-server (unordered) and context run; ~60k vs Go ~30k requests/s (loaded machine); full test suite green on the merge at c2ed2ab.
- **Surprises:** merging after M58 broke named handlers passed to HandleFunc (M58's func-value rule); reconciled in callbacks.go (pinLibraryCallback: library callback modes only when every value use is a direct library argument), with a fail fixture for the stored-handler case. M61's receiver nil rule required Header.Clone to check len.
- **Follow-ups:** HandleFunc functions for one route run one at a time; bodies fully buffered; Request.Context() never cancelled; Serve's listener failure closes connections; no TLS (http-client example marked network); translator bugs recorded in progress (map append with a borrowed key, delete-key parameters inferred mutable, undefined _tN in nested range calls, req.Host = req.URL.Host as a partial move, value-receiver String ignored for non-Copy types).
- Commits: `git log --grep '^M34-networking'`.

## Goal (approved)
GBC programs can open TCP connections and serve and fetch HTTP/1.1 over
them: `net` (TCP listen/dial/accept, owned descriptors), `net/url` and a
minimal `net/http` server and client, written in Go under
`stdlib/gosrc` (GBC only where Go cannot spell it). Go by Example's
http-server, tcp-server and url-parsing build and behave as under Go;
http-client builds (it needs the network and TLS, so it is not run).

## Design
[0050-networking](../../docs/design/0050-networking.md):
- Sockets are blocking and every waiting call hands the processor over
  (0017/0036 decision 4); no network poller in this plan.
- Descriptors are owned and closed by destructors; `Close` takes a
  shared receiver and shuts the socket down (waking blocked calls), so
  no call can reach a reused descriptor.
- Handlers receive `mut[ResponseWriter]` and `mut[Request]` borrowed for
  the call; request bodies are read into owned buffers before the
  handler runs; responses are buffered and sent with a length.
- `Handler` values are shared by connection goroutines through `arc`
  (`ServeHTTP` is a shared method); `HandleFunc` functions sit behind a
  per-route mutex until M58 can mark function types thread-safe.

## Decided (2026-12-05, delegated)
- **Hybrid mechanics.** Superseded by M53: the packages are Go under
  `stdlib/gosrc/{net,net/url,net/http}`, lowered by `go run
  ./stdlib/lower` and kept current by `TestLoweredCurrent`; GBC-only
  parts (externs, borrowed function types, `arc`/`mutex` handles) in
  gbc-tagged files with `!gbc` twins. Public names are Go's.
- **Scope.** Server and client (`Get`, `Head`, `Post`, `NewRequest`,
  `Client.Do`); TLS, HTTP/2, gzip, cookies and multipart are out
  (`https` fails with Go's unsupported-scheme error). Prerequisites:
  `bytes`, `bufio`, `strconv`, `io.ReadAll` exist; `net/url` is part of
  this plan.
- **Handler signature.** `ServeHTTP(w mut[ResponseWriter], r
  mut[Request])`; `ResponseWriter` stays an interface (`Header` returns
  a `mut[Header]` borrow of the writer, so it is a gbc-tagged
  declaration); the translator adapts user handlers to it (0036 T7's
  adapter literal where modes differ).
- **Ownership of the request.** Owned by the connection goroutine and
  lent for the call; the body is read into an owned buffer first, so
  nothing borrows the connection; handlers may move or clone parts.
- **Shared handler state.** `Handler` values are owned interfaces (Send
  and Sync) shared through `arc` and called through the shared
  `ServeHTTP`; `HandleFunc` functions are owning closures behind a
  per-route mutex (calls of one route serialized). The thread-safety
  marking is M58's; this plan uses the existing Send/Sync checks and
  records the dependency (0050 decision 8).
- **`http.Handler` interface values.** Shared through `arc`, no new
  Sync bound needed: every owned interface value is Send and Sync
  (0039), and a mutating `ServeHTTP` does not implement `Handler`.
- **Header map order.** Insertion order in GBC; differential tests sort.
  Canonicalization (`CanonicalHeaderKey`) is in scope; `net/textproto`
  is not provided as a package.
- **Poller design.** No poller in M34 (one thread per blocked
  connection through the handoff); epoll, deadlines and server timeouts
  are a later plan. Goroutines in network calls are in a system call
  (never deadlocked) and count as blocked at exit.
- **Errors.** `*net.OpError` with Go's text, `net.ErrClosed`, `io.EOF`,
  `http.ErrServerClosed`, `*url.Error` around client errors.
- **Verification.** Loopback differential tests (one program, server and
  client, Go vs GBC with the leak check); fail fixtures; `make tsan` and
  `make sanitize` on them; a request-parser fuzz target; Go by Example
  servers driven by the harness; a requests/s benchmark recorded (no
  bar).
- **Design doc.** 0050-networking.md (accepted, delegated).

## Constraints
- Concurrent plans: M61 (translator), M58 (function-type directives),
  M42 (encoding/json, reflect) and M41's regexp work: translator edits
  stay minimal and focused (new package names, a fix with a fixture);
  no edits to `stdlib/unicode`, `regexp` or reflection code.
- Runtime changes (`runtime/`): `make sanitize` and `make tsan` for the
  affected tests, and `go test ./internal/driver -run TestSched`.
- No new libc dependency outside the socket calls (`socket`, `bind`,
  `listen`, `accept4`, `connect`, `shutdown`, `setsockopt`,
  `getsockname`, `getpeername`, `send`, `recv`), checked by
  `TestNoGCDependencies`.

## Out of scope
An epoll poller, deadlines (`SetDeadline`) and server timeouts; UDP,
Unix sockets, DNS beyond `localhost`; TLS, HTTP/2, gzip, cookies,
multipart forms, `httptest`, `httputil`, `Flusher`, `Hijacker`;
streaming bodies; Go 1.22 wildcard patterns; `r.Context()` cancellation
(Go by Example `context` stays rejected).

## Acceptance (milestone)
- Differential tests for `net`, `net/url` and `net/http` (server and
  client over loopback) equal Go's output, leak-free; fail fixtures for
  0050's rejected examples.
- `make gobyexample`: http-server, tcp-server and url-parsing `ok` (or
  `shape`); http-client compiles (`network`).
- `make tsan` and `make sanitize` clean on the networking tests;
  `TestLoweredCurrent`, `TestNoGCDependencies` green.
- 0050 `Status: implemented (M34)`; `docs/limitations.md`,
  `docs/testing.md`, `docs/performance.md`, 0014 (package list) updated.

## Tasks
[M34-networking.tasks.yaml](M34-networking.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `net`: TCP sockets, externs, runtime exit accounting | — |
| T2 | `net/url` | — |
| T3 | `net/http` server | T1, T2 |
| T4 | `net/http` client | T3 |
| T5 | Go by Example servers, fuzz target, benchmark, docs | T1-T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | Activated: open questions decided, 0050 written, tasks T1-T5 (delegated planning). | human (delegated) |

## Draft (2026-11-17 to 2026-12-05)

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`). The direction below fits the new approach: the bottom (`net`,
externs, the epoll poller) is GBC in gbc-tagged stdlib files; the HTTP
subset is written as Go with directives in `stdlib/gosrc/net/http` and
lowered by `stdlib/lower`, not translated by `gbc translate`; importers
read its signatures from M49 summaries. It needs `bytes`, `bufio`,
`net/url` and `strconv` (M41) first.


Queued in the 2026-11-17 planning session, after a user asked how to
handle a small Go HTTP server (`http.HandleFunc` + `ListenAndServe`) that
`gbc translate` rejects: `cannot find package "net/http": it is not a GBC
standard-library package`.

### Goal (draft)
GBC programs cannot do any networking today: the standard library has no
`net`, user code cannot declare externs or make system calls (`syscall`,
`unsafe` and cgo are rejected, 0017 "Blocking system calls"), and the
scheduler has no network poller (0017 lists it as a non-goal). This plan
would let a program like the following build with `gbc build` after
`gbc translate`, and serve the same responses as Go:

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

Likely layers, each a candidate task group:
1. **`net`**: `Listen("tcp", addr)`, `Listener.Accept`, `Dial`, `Conn`
   implementing `io.Reader`/`io.Writer`, `Close`; IPv4/IPv6 TCP only.
   Stdlib externs over `socket`/`bind`/`listen`/`accept4`/`connect`/
   `read`/`write`/`close`, owned file descriptors closed by `Drop`.
2. **Network poller**: non-blocking sockets parked on epoll (Linux), so a
   goroutine blocked on a connection holds no OS thread. Without it each
   blocked connection costs a thread through the existing
   `entersyscall` handoff (bounded by `GBC_MAXTHREADS`).
3. **`net/http` server subset**: `HandleFunc`, `Handle`, `ServeMux`,
   `ListenAndServe`, `Request` (method, URL path/query, `Header`, body as
   an `io.Reader`), `ResponseWriter` (`Header`, `Write`, `WriteHeader`),
   HTTP/1.1 with keep-alive; one goroutine per connection.
4. **Translator**: signatures for the new packages (read from the library
   source, as for `sort`/`slices` since M29), and a translate fixture for
   the program above.

### Proposed direction: hand-written bottom, translated top
Agreed in the 2026-11-17 planning session as the starting direction
(not yet approved as the plan).

**Do not translate Go's own `net` / `net/http`.** Measured on the local
Go toolchain: `net/http` is ~30 000 lines and `net` ~19 000 (non-test),
importing ~60 packages including `reflect`, `unsafe`, `syscall`,
`crypto/tls`, `compress/gzip`, `context`, `mime/multipart` and the
vendored HTTP/2 packages. GBC rejects `unsafe`/`reflect`/`syscall`, and
most of the rest has no GBC counterpart. The bottom of the stack
(`internal/poll`, the runtime netpoller) is joined by `go:linkname`
(9 files in `net` + `internal/poll`), which is not Go that can be
ported: in GBC only the stdlib may declare externs. The object graph
(conn ↔ server ↔ response, a background read goroutine sharing the
conn with the handler) needs shared mutable pointers across goroutines;
`-rc` gives `rc[cell[T]]`, which is not Send, and the translator never
introduces `arc`, so the concurrent core would not translate, and a
translation would expose `rc[cell[...]]` in its public API.

**Instead:**
1. **Hand-write the bottom.** `net` (~300–500 lines): stdlib externs
   over `socket`/`bind`/`listen`/`accept4`/`connect`/`read`/`write`/
   `close`, owned fds closed by `Drop`; plus the epoll poller in the
   runtime (layer 2 above). Unavoidable on any route.
2. **Write the HTTP subset as plain Go, in translator-friendly style,
   then translate it.** Single owners, one goroutine owning each
   connection, no back pointers. Plausibly 1 000–2 000 lines: request
   parsing, headers, `ServeMux`, the response writer, keep-alive. Run
   it through `gbc translate`, hand-polish the output, check the result
   in as `stdlib/_src/net/http`. Keep the Go original in the repo (e.g.
   `stdlib/_go/net/http`, location to decide) so the translation can be
   regenerated and diffed.
3. **The Go original is the test oracle.** It runs under `go run`
   against Go's real `net/http` client, so the same differential tests
   exercise both, as with the existing Go twins.

What this saves: hand-porting the HTTP layer, and it dogfoods the
translator on a real library (translator gaps found become maintenance
fixes or plan change requests). What it does not save: layers 1–2, and
the ownership questions below (handler signature, request ownership,
shared handler state), which shape the Go original too.

### Go by Example targets (added 2026-11-21)
The Go by Example run (M37) adds concrete targets: http-server,
http-client, tcp-server (`net.Listen`, `log`), url-parsing (`net/url`,
`net.SplitHostPort`, `url.ParseQuery`), and context (`net/http` with
`r.Context()`; `context` itself is in M39).

### Open questions (answered above, 2026-12-05)

- **Hybrid mechanics.** Is the translated `net/http` regenerated by a
  `make` target and checked for drift (like `make roadmap`), or a
  one-time translation edited by hand afterwards? Where the Go original
  lives, and whether its public API must match Go's names exactly.
- **Scope.** Server only, or also `http.Get`/`Client`? TLS (`crypto/tls`)
  is presumably out — confirm. `net/url`, `bytes`, `io.ReadAll` needed
  as prerequisites?
- **Handler signature in GBC.** Proposed: `func(w mut[ResponseWriter],
  req ref[Request])`. Is `ResponseWriter` an interface (as in Go, so
  tests can supply their own) or a concrete struct? What does the
  translator map Go's `(http.ResponseWriter, *http.Request)` to?
- **Ownership of the request.** Body is a borrowed reader valid for the
  handler call only? Can a handler move parts of the request (headers,
  body bytes) into longer-lived state, or must it `clone`?
- **Shared handler state.** Go handlers often capture state shared by all
  connections. Since each connection runs on its own goroutine, captured
  state must be Send/Sync (`arc[mutex[T]]`, atomics); `HandleFunc` would
  take an owning, sendable closure (`*func`). Confirm the rule and the
  diagnostic when a handler borrows a local.
- **`http.Handler` interface values** (`http.Handle("/", myHandler)`):
  owned box shared across connection goroutines — needs `arc`-like
  sharing or a Sync bound on the interface.
- **Header map order.** GBC maps iterate in insertion order, Go's
  randomly; differential tests must compare sorted output or accept
  GBC's order. `Header` canonicalization (`textproto`) in scope?
- **Poller design.** epoll only (Linux, the supported platform), or an
  abstraction for kqueue later? Integration with timers (`time.Sleep`
  shares the scheduler's wait path), deadlines (`SetDeadline`), and
  deadlock detection (a goroutine parked on the poller is not deadlocked).
- **Errors.** `net.Error`, `*net.OpError` shapes; which `errors.Is`
  targets (`net.ErrClosed`, `io.EOF`) must work.
- **Verification.** Differential tests against Go over loopback;
  sanitize/tsan for the poller; a fuzz target for the HTTP request
  parser; a benchmark (requests/s and memory per idle connection vs Go)
  with a bar to agree on.
- **Design doc.** Needs a new proposal (`docs/design/00NN-networking.md`; 0031 is taken by M35)
  accepted before tasks are written.
