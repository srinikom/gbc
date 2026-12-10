---
id: M107-gob-net-rpc
title: gob, net/rpc and jsonrpc
status: queued
priority: 84
summary: encoding/gob (Go's wire format; a GBC-syntax decoder over MutValue), net/rpc server and client, net/rpc/jsonrpc (0079 decisions 5-8)
---

# M107: gob, net/rpc and jsonrpc

Queued 2026-12-09 (split from M79). Not planned or approved yet. Its
design is 0079 decisions 2 and 5-8, accepted with M79; the design
choices are already taken under the delegation.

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

## Open questions (planning)
- Demand: activate when a corpus or application package reaches gob or
  rpc.
- `rpc.HandleHTTP`/`DialHTTP` and the debug page: provide once M101's
  `Hijacker` exists (debug page also needs html/template, M81), or
  keep listing them in docs/limitations.md.
- Lowering Go's gob decoder instead of the GBC-syntax one, once M92
  decides the Go-input build-then-store rule.

## Depends on
- M79 T2 (reflective-call thunks, `reflect.Func`) for the rpc server.
- M101 T9 (`Hijacker`) for `HandleHTTP`/`DialHTTP` only.

## Draft tasks (not approved)
Design: [0079](../../docs/design/0079-reflection-driven-packages.md)
decisions 2 and 5-8.

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `encoding/gob` encoder, wire format, registry and type cache behind mutexes (lowered) (d5) | — |
| T2 | `encoding/gob` decoder in GBC syntax over `MutValue`; fuzz against Go (d2, d5) | T1 |
| T3 | `net/rpc` server: method tables (M79 T2's thunks), `Register` check of mutating receivers, `rpc.Conn` (d6) | T2, M79 T2 |
| T4 | `net/rpc` client: owned replies, `Go` owning its reply, shared `*Call` (d7) | T3 |
| T5 | `net/rpc/jsonrpc` lowered over encoding/json (d8) | T4 |
| T6 | Docs, stdcov, full `make check` | T1-T5 |
