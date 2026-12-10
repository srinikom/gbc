---
id: M103-crypto-tls
title: crypto/tls
status: queued
priority: 76
summary: crypto/tls (connections, Config sharing, session caches) and HTTPS in net/http; split from M76
---

# M103: crypto/tls

Queued 2026-12-09, split from M76 (0077 decision 1, delegated). Not
planned or approved yet.

## Goal
`crypto/tls` (14 392 lines; 4 first-gate diagnostics in the 2026-12-05
survey, hiding the rest) with `fips140/tls12`, `tls13` and
`fips140tls`, and HTTPS in `net/http` (Transport and Server), ALPN,
system roots from M102. Its own design. 10+ sessions.

## Open questions (planning)
From 0077 "Later plans":
1. `tls.Config` shared by connections and goroutines (Go: not to be
   modified after first use): a `//gbc:shared arc` library type (the
   human's 2026-12-09 rule, 0076), read-only after construction, with
   the same template-writing problem as X.509 (a **soundness question
   for the human** if writes through a uniquely held `arc` are
   proposed).
2. `tls.Conn`: one goroutine reading, one writing and a third closing
   at once: input and output halves behind their own mutexes
   (`//gbc:guards`), a Sync `Conn` shared through `arc`.
3. `Config` callbacks (`GetCertificate`, `VerifyPeerCertificate`, ...)
   called from handshake goroutines: thread-safe function types (0048,
   M58; 0078's owning `*func(sync, ...)`).
4. Session ticket keys and the client session cache (mutex-guarded
   LRU).

## Depends on
- M102-rsa-ecdsa-x509
- M99-os-net-http-slog-coverage, M101-net-io (net/http, connections)
