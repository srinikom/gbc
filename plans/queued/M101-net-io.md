---
id: M101-net-io
title: Network I/O
status: queued
priority: 74
summary: Deadlines, dialers, DNS, UDP and Unix sockets, net.Pipe, descriptor hand-off, HTTP timeouts, Hijacker/ResponseController and ClientConn (0078 decisions 9-13)
---

# M101: Network I/O

Queued 2026-12-09 (split from M99, 0078 decision 0). Not planned or
approved yet. Its design is 0078 decisions 9-13, accepted with M99:
the design choices are already taken under the delegation (poll-based
deadlines, 9 (a); `getaddrinfo` for hosts and Go's DNS client for
records, 10 (a); `Hijacker` through an `arc` of the connection, 13).

## Goal
Provide the network-I/O members of `net`, `net/http` and `os` that M99
leaves out (about 150 by stdcov, 2026-12-09): deadlines on connections,
listeners and pipes without a network poller; `Dialer`,
`ListenConfig` and TCP socket options; DNS lookups by name and
records; UDP and Unix sockets, `net.Pipe` and `Buffers`; descriptor
hand-off (`FileListener`, `TCPListener.File`, ...); server and client
timeouts; `Hijacker`, `ResponseController` and `ClientConn`. Each with
differential tests against Go, `make sanitize` and `make tsan`.

## Open questions (planning)
- None of design: 0078 decisions 9-13 are decided. At approval, check
  the draft tasks against M99's outcome (T1's address values, T3's
  handler type) and whether M66's stack reuse changes the cost of a
  thread per blocked connection.
- The epoll poller (0050) stays an unresolved question; decision 9's
  per-descriptor state moves into it later without API change.

## Depends on
- M99 T1 (address values). M107's `net/rpc` `HandleHTTP`/`DialHTTP`
  depends on this plan's `Hijacker` task (T9 below).

## Draft tasks (not approved)
Design: [0078](../../docs/design/0078-os-net-http-slog-coverage.md)
decisions 9-13.

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Poll-based deadlines: `Conn`/listener/`os.File` deadlines, `os.ErrDeadlineExceeded`, a wake `eventfd` per descriptor (d9 a) | — |
| T2 | Dialing: `DialTimeout`, `Dialer`, `ListenConfig.Listen`, `TCPConn` options, MultipathTCP as plain TCP (d9) | T1 |
| T3 | Host lookups over `getaddrinfo`/`getnameinfo`, `Resolver` methods, dialing by name, `DNSError` (d10 a) | T2 |
| T4 | UDP: `UDPConn`, `ListenUDP`, `DialUDP`, `PacketConn`, multicast; `log/syslog` over udp (d11) | T1 |
| T5 | Unix sockets, `net.Pipe`, `Buffers` (d11) | T1 |
| T6 | Descriptor hand-off: `FileConn`, `FileListener`, `FilePacketConn`, `.File()` (d12) | T4, T5 |
| T7 | DNS records (`LookupMX`, `NS`, `SRV`, `TXT`) through Go's pure-Go DNS client, lowered (d10 a) | T3, T4 |
| T8 | HTTP timeouts: `Server` Read/ReadHeader/Write/Idle timeouts, `Client.Timeout`, request contexts (d9) | T1, T2 |
| T9 | `Hijacker`, `ResponseController`, `ClientConn` (d13) | T1, T8 |
| T10 | Close-out: docs (0050 amended), limitations, performance, stdcov, Go by Example, full `make check` | T1-T9 |
