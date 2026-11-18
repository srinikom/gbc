---
id: M34-networking
title: Networking and a minimal net/http
status: queued
priority: 34
summary: A net package (TCP sockets), a network poller in the scheduler, and a minimal net/http server so ordinary Go HTTP programs build and translate
---

# M34: Networking and a minimal `net/http` (draft)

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

## Open questions (resolve before activating)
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
- **Design doc.** Needs a new proposal (`docs/design/0031-networking.md`)
  accepted before tasks are written.

Tasks are written when this plan is activated, not before.
