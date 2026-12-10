---
id: M101-net-io
title: Network I/O
status: active
priority: 74
approved: 2026-12-09
approval: delegated by the human (2026-12-09; the human: "activate all four"); no soundness decisions (design 0078 decisions 9-13, decided under the delegation)
summary: Deadlines, dialers, DNS, UDP and Unix sockets, net.Pipe, descriptor hand-off, HTTP timeouts, Hijacker/ResponseController and ClientConn (0078 decisions 9-13)
---

# M101: Network I/O

Queued 2026-12-09 (split from M99, 0078 decision 0). Approved
2026-12-09 under the human's delegation (the human: "activate all
four"), on main 852f9104. Its design is 0078 decisions 9-13, accepted
with M99: poll-based deadlines (9 (a)); `getaddrinfo` for hosts and
Go's DNS client for records (10 (a)); UDP, Unix sockets, `net.Pipe`
and `Buffers` (11); descriptor hand-off by `dup` (12); `Hijacker`
through an `arc` of the connection (13).

## Goal
Provide the network-I/O members of `net`, `net/http` and `os` that M99
leaves out (about 150 by stdcov, 2026-12-09): deadlines on connections,
listeners and pipes without a network poller; `Dialer`,
`ListenConfig` and TCP socket options; DNS lookups by name and
records; UDP and Unix sockets, `net.Pipe` and `Buffers`; descriptor
hand-off (`FileListener`, `TCPListener.File`, ...); server and client
timeouts; `Hijacker`, `ResponseController` and `ClientConn`. Each with
differential tests against Go, `make sanitize` and `make tsan`.

## Decided
- Delegated (2026-12-09, 0078): 9 (a), poll-based deadlines on the
  existing blocking design (a wake `eventfd` per descriptor with a
  deadline; a thread per blocked connection, as today); 10 (a),
  `getaddrinfo`/`getnameinfo` for hosts, Go's pure-Go DNS client
  (lowered) for MX/NS/SRV/TXT, a context does not interrupt a running
  `getaddrinfo` (Go's cgo resolver has the same limit); 11 and 12 as
  written; 13, `Hijack` untracks the connection and returns an owned
  `net.Conn` holding the connection's `arc`, later `ResponseWriter`
  calls return `ErrHijacked`; `ResponseController` a borrowing struct
  over the `ResponseWriter`. No soundness decision (owned values,
  `arc`, shared methods; no new rule).
- At approval (delegated, 2026-12-09): the draft tasks were checked
  against M99's tasks. T3, T4 and T5 build on M99 T1's address values
  (`UDPAddr`, `UnixAddr`, `Resolve*Addr`); T9's fixtures use handlers
  in M99 T3's form (0078 decision 3 (C)). These cross-plan
  dependencies are stated in the task text (deps name only this plan's
  tasks). M66's stack reuse does not change the design (a thread per
  blocked connection); T10 records the cost of many blocked
  connections in docs/performance.md.

## Open questions (planning)
- The epoll poller (0050) stays an unresolved question; decision 9's
  per-descriptor state moves into it later without API change.

## Tasks
[M101-net-io.tasks.yaml](M101-net-io.tasks.yaml).
Design: [0078](../../docs/design/0078-os-net-http-slog-coverage.md)
decisions 9-13.

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Poll-based deadlines: `Conn`/listener/`os.File` deadlines, `os.ErrDeadlineExceeded`, a wake `eventfd` per descriptor (d9 a) | — |
| T2 | Dialing: `DialTimeout`, `Dialer`, `ListenConfig.Listen`, `TCPConn` options, MultipathTCP as plain TCP (d9) | T1 |
| T3 | Host lookups over `getaddrinfo`/`getnameinfo`, `Resolver` methods, dialing by name, `DNSError` (d10 a) | T2 (and M99 T1) |
| T4 | UDP: `UDPConn`, `ListenUDP`, `DialUDP`, `PacketConn`, multicast; `log/syslog` over udp (d11) | T1 (and M99 T1) |
| T5 | Unix sockets, `net.Pipe`, `Buffers` (d11) | T1 (and M99 T1) |
| T6 | Descriptor hand-off: `FileConn`, `FileListener`, `FilePacketConn`, `.File()` (d12) | T4, T5 |
| T7 | DNS records (`LookupMX`, `NS`, `SRV`, `TXT`) through Go's pure-Go DNS client, lowered (d10 a) | T3, T4 |
| T8 | HTTP timeouts: `Server` Read/ReadHeader/Write/Idle timeouts, `Client.Timeout`, request contexts (d9) | T1, T2 |
| T9 | `Hijacker`, `ResponseController`, `ClientConn` (d13) | T1, T8 (and M99 T3) |
| T10 | Close-out: docs (0050 amended), limitations, performance, stdcov, Go by Example, full `make check` | T1-T9 |

## Depends on
- M99 T1 (address values) for T3, T4 and T5; M99 T3 (handler closures,
  0078 decision 3 (C)) for T9. M107's `net/rpc` `HandleHTTP`/
  `DialHTTP` depends on this plan's T9 (`Hijacker`).

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
