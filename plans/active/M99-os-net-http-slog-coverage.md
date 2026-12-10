---
id: M99-os-net-http-slog-coverage
title: Fill out os, net, net/http and log/slog
status: active
priority: 67
approved: 2026-12-09
approval: delegated by the human (2026-12-09); soundness decision of design 0078 by the human (2026-12-09): 3 (C)
summary: Provide the missing members of os, the net address values, net/http handlers, file serving, the 1.22 mux, server lifecycle and log/slog (about 210 by stdcov, 2026-12-09); network I/O split to M101
---

# M99: Fill out os, net, net/http and log/slog

Queued 2026-12-09. Approved 2026-12-09 under the human's delegation
(design 0078), on main 3ac64a40. Split the same day (0078 decision 0):
deadlines, dialers, DNS, UDP and Unix sockets, `net.Pipe`, descriptor
hand-off, HTTP timeouts, `Hijacker`/`ResponseController` and
`ClientConn` moved to the queued plan M101-net-io.

## Goal
docs/stdlib-coverage.md (2026-12-09) shows the largest gaps in
packages GBC already provides: `net` 46 / 205, `net/http` 73 / 150,
`os` 66 / 131, `log/slog` 48 / 108. Real programs reach these far more
often than the missing packages of M77-M83. Provide the missing
functions and methods of os, the `net` address values and interfaces,
`net/http` handlers, file serving, the 1.22 mux, server lifecycle and
helpers, and `log/slog` (about 210 members), each with differential
tests against Go. Order: corpus first (pflag, mapstructure, uuid,
httprouter, gorilla/mux, doublestar), then the members modern programs
use most (slog's `Handler`/`SetDefault`, 1.22 mux patterns,
`Shutdown`), then the rest. Go by Example needs nothing here: its uses
of these packages already compile.

## Out of scope
- By design (0064's member mechanism, rejected at the use with a
  reason and an alternative): `SyscallConn` of files, connections and
  listeners; `os.Process.WithHandle`; `UnixConn.ReadMsgUnix`/
  `WriteMsgUnix` (descriptor passing); `http.CloseNotifier`
  (deprecated).
- M101-net-io: 0078 decisions 9-13 (deadlines, dialers, DNS, UDP, Unix
  sockets, `net.Pipe`, descriptor hand-off, HTTP timeouts, `Hijacker`,
  `ResponseController`, `ClientConn`).
- M76 / M103 (TLS): `ListenAndServeTLS`, `ServeTLS` and the `Server`
  forms, `httptest.Server.Certificate`.
- Not provided, no plan: raw IP sockets (`IPConn`, `DialIP`,
  `ListenIP`, `Dialer.DialIP`). Not provided pending an owning
  `log.Logger`: `slog.NewLogLogger` (as `syslog.NewLogger`, 0068).
- `reflect` stays with M92 and its successors (M106).

## Decided
- The human (soundness, 2026-12-09): 0078 decision 3 (C):
  `http.HandlerFunc` and `HandleFunc` are thread-safe owning closures
  `*func(sync, ...)` (the owning form of 0048's borrowing
  `func(sync, ...)`), falling back to a per-closure lock when the
  closure is not thread-safe.
- Delegated (2026-12-09): split the plan (d0, M101); slog's two-form
  handlers (d6 a); `Value` owning its `any` (d7 a); `LevelVar` as an
  `arc` handle copied where Go copies the pointer (d8); `ReplaceAttr`
  and `Server.ConnState` under d3 (C) (thread-safe, else lock-guarded
  as 0069's closure fields); `NewLogLogger` not provided; for M101:
  poll-based deadlines (d9 a), `getaddrinfo` for hosts plus Go's DNS
  client for records (d10 a), `Hijacker` moving the connection out
  through an `arc` (d13).
- Decided under the delegation, no new rule: d1, d2, d4, d5, d11, d12,
  d14, d15 as written in 0078; the out-of-scope-by-design list.

## Tasks
[M99-os-net-http-slog-coverage.tasks.yaml](M99-os-net-http-slog-coverage.tasks.yaml).
Design: [0078](../../docs/design/0078-os-net-http-slog-coverage.md).

| ID | Task | Corpus | Deps |
|------|--------|----------|-------------|
| T1 | `net` address values: `IPNet`, masks, `ParseCIDR`, `IP` text methods, MAC, `UDPAddr`/`UnixAddr` values (d1) | pflag, mapstructure | — |
| T2 | `net.Interfaces` and friends over `getifaddrs` (d2) | google/uuid | T1 |
| T3 | `http.HandlerFunc` as `*func(sync, ...)` with a lock fallback, `HandleFunc` under the same rule, `StripPrefix`, `MaxBytesHandler`, `TimeoutHandler`, ... (d3 (C)) | httprouter, gorilla/mux | — |
| T4 | `os` file and environment members: `Readdir`, `Pipe`, `ExpandEnv`, `UserConfigDir`, ... (d4) | pflag tests | — |
| T5 | `os` links, modes, times; `DirFS`, `CopyFS`; io/fs `ReadLinkFS` (d4) | doublestar, x/mod tests | T4 |
| T6 | `http` file serving: `FileServer`, `FileSystem`, `Dir`, `ServeContent`, ... (d5) | httprouter | T3, T4, T5 |
| T7 | Go 1.22 `ServeMux` patterns, `PathValue` (d14) | — | — |
| T8 | `Server.Shutdown`, `RegisterOnShutdown`, `ConnState`, `Protocols` (d14) | — | T3 |
| T9 | `net/http` request, client and proxy helpers; `CrossOriginProtection` | — | T6, T7 |
| T10 | `slog.Value` owning its `any`; accessors; `LevelVar` (d7 a, d8) | — | — |
| T11 | `slog.Handler` interface, `Record`, owning/borrowing Text/JSON handlers, `MultiHandler` (d6 a) | (M79 slogtest) | T10 |
| T12 | `Default`/`SetDefault`, `...Context`, `ReplaceAttr`, `AddSource` (d8) | — | T3, T11 (and M94 T6, T17) |
| T13 | `os.Process`: `FindProcess`, `StartProcess`, `Wait`, `ProcessState` (d15) | — | — |
| T14 | `os.Root` (d15) | — | T5 |
| T15 | Out-of-scope registrations, docs, stdcov, corpus re-run, full `make check` | all | T1-T14 |

## Depends on
- M94 T6 (`uintptr`) and T17 (`runtime.Caller` call-site table) for
  T12's `AddSource`/`Record.PC` only. M79's `testing/slogtest` depends
  on M99 T11; M101 depends on M99 T1; M107's `net/rpc` `HandleHTTP`
  depends on M101 T9 (Hijacker).

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | Split (0078 decision 0): decisions 9-13 (deadlines, dialers, DNS, UDP, Unix sockets, `net.Pipe`, descriptor hand-off, HTTP timeouts, `Hijacker`, `ResponseController`, `ClientConn`) moved to the new queued plan M101-net-io; M99 keeps 15 tasks | planning, delegated |
