---
id: M107-gob-net-rpc
title: gob, net/rpc and jsonrpc
status: active
priority: 84
approved: 2026-12-09
approval: delegated by the human (2026-12-09; the human: "activate all four"); no soundness decisions of its own (design 0079 decisions 2 and 5-8, decided under the delegation; it uses M79's reflect.Func, the human's 0079 3 (a))
summary: encoding/gob (Go's wire format; a GBC-syntax decoder over MutValue), net/rpc server and client, net/rpc/jsonrpc (0079 decisions 5-8)
---

# M107: gob, net/rpc and jsonrpc

Queued 2026-12-09 (split from M79). Approved 2026-12-09 under the
human's delegation (the human: "activate all four"), on main e592696b,
without corpus demand. Its design is 0079 decisions 2 and 5-8,
accepted with M79; the design choices were taken under the
delegation.

## Goal
`encoding/gob` (encoder and wire format lowered from Go 1.26.2; the
decoder in GBC syntax over `MutValue`, 0079 decision 2; registry and
type cache behind mutexes so `Register` works from `main`), `net/rpc`
(server method tables through M79's call thunks with the receiver lent
shared; connections through a GBC `rpc.Conn` interface with shared
`Read`/`Write`/`Close`; rpc methods that write their receiver reported
at `Register`; client replies built as owned values and moved to the
caller, `Go` owning its reply, `*Call` a shared handle) and
`net/rpc/jsonrpc`. No corpus package or Go by Example program reaches
them (2026-12-09).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `encoding/gob` | 4851 | 79 | reflect 51, borrowing-struct 20, translate 6, global-mutation 2 |
| `net/rpc` | 1144 | 5 | reflect 3, waitgroup 2 |
| `net/rpc/jsonrpc` | 258 | 1 | global-mutation 1 |

## Decided
- Delegated (2026-12-09, 0079): 2, gob's decoder and rpc's reply path
  build values in GBC syntax over `MutValue` (no wait on M92); 5, Go's
  API and wire format, registry and type cache behind mutexes so
  `Register` works at any time; 6, the GBC-only `rpc.Conn` interface
  (shared `Read`/`Write`/`Close`), rpc methods with a mutating receiver
  reported at `Register`, receivers Send and Sync; 7, client replies
  built as owned values and moved to the caller, `Go` owning its reply,
  `*Call` a shared handle set once before `Done`; 8, jsonrpc lowered.
- At approval (delegated, 2026-12-09): `HandleHTTP`/`DialHTTP` are
  provided in T6 over M101 T9's `Hijacker` (0079 decision 6 provides
  them once `Hijacker` exists); the debug page (`debug.go`,
  html/template) stays not provided, listed in docs/limitations.md.
- At approval (delegated, 2026-12-09): no corpus or application package
  reaches gob or rpc (2026-12-09); activated at the human's word.

## Open questions (planning)
- Lowering Go's gob decoder instead of the GBC-syntax one once M92's
  Go-input build-then-store rule lands: a later, separate change, not
  this plan.

## Tasks
[M107-gob-net-rpc.tasks.yaml](M107-gob-net-rpc.tasks.yaml).
Design: [0079](../../docs/design/0079-reflection-driven-packages.md)
decisions 2 and 5-8.

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `encoding/gob` encoder, wire format, registry and type cache behind mutexes (lowered) (d5) | — |
| T2 | `encoding/gob` decoder in GBC syntax over `MutValue`; fuzz against Go (d2, d5) | T1 |
| T3 | `net/rpc` server: method tables (M79 T2's thunks), `Register` check of mutating receivers, `rpc.Conn` (d6) | T2 (and M79 T2) |
| T4 | `net/rpc` client: owned replies, `Go` owning its reply, shared `*Call` (d7) | T3 |
| T5 | `net/rpc/jsonrpc` lowered over encoding/json (d8) | T4 |
| T6 | `HandleHTTP`/`DialHTTP` over `Hijacker`; docs, stdcov, full `make check` | T1-T5 (and M101 T9) |

## Depends on
- M79 T2 (reflective-call thunks, `reflect.Func`) for T3 (the rpc
  server) and so for T4-T6.
- M101 T9 (`Hijacker`) for T6 (`HandleHTTP`/`DialHTTP`).
- These are stated in the task text (deps name only this plan's tasks).

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | At approval: T6 also provides `HandleHTTP`/`DialHTTP` over M101 T9's `Hijacker` (the draft's open question) | planning, delegated |
