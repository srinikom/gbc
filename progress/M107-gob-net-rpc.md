# Progress: M107-gob-net-rpc

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0079 decisions 2 and 5-8, accepted with M79; 6 tasks written). No task started. Ready task: T1 (then T2). T3 also needs M79 T2 (reflective-call thunks) done; T6 needs M101 T9 (`Hijacker`).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0079 decision 2: gob's decoder and rpc's reply path build values in GBC syntax over `MutValue` (creatable types only); no dependency on M92.
- 2026-12-09 (planning, delegated): 0079 decision 5: Go's gob API and wire format; `Encoder[a]`/`Decoder[a]` borrow their streams; registry and type-info cache in package-private mutex-guarded tables.
- 2026-12-09 (planning, delegated): 0079 decision 6: rpc method tables through M79's thunks with the receiver lent shared; the GBC-only `rpc.Conn` interface (shared Read/Write/Close); mutating-receiver rpc methods reported at `Register`.
- 2026-12-09 (planning, delegated): 0079 decisions 7 and 8: client replies built as owned values and moved to the caller; `Go` owns its reply; `*Call` a shared handle set once before `Done`; jsonrpc lowered over encoding/json.
- 2026-12-09 (planning, delegated): `HandleHTTP`/`DialHTTP` provided in T6 over M101 T9's `Hijacker`; the debug page (html/template) not provided.
- 2026-12-09 (planning, delegated): cross-plan dependencies stated in task text, not deps: T3 needs M79 T2; T6 needs M101 T9.

## Blockers
- (none)

## Log
- 2026-12-09: approved (the human: "activate all four", under the delegation); tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
