---
id: M34-networking
title: Networking and a minimal net/http
status: queued
priority: 11
summary: A net package (TCP sockets), a network poller in the scheduler, and a minimal net/http server so ordinary Go HTTP programs build and translate
---

# M34: Networking and a minimal `net/http` (draft)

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

## Goal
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

## Proposed direction: hand-written bottom, translated top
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

## Go by Example targets (added 2026-11-21)
The Go by Example run (M37) adds concrete targets: http-server,
http-client, tcp-server (`net.Listen`, `log`), url-parsing (`net/url`,
`net.SplitHostPort`, `url.ParseQuery`), and context (`net/http` with
`r.Context()`; `context` itself is in M39).

## Open questions (resolve before activating)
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

Tasks are written when this plan is activated, not before.
