# Progress: M79-reflection-driven-packages

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0079 accepted, 5 tasks written); `encoding/gob`, `net/rpc` and `net/rpc/jsonrpc` split to the queued plan M107-gob-net-rpc. No task started. Ready tasks: T1, T2. T4 (slogtest) waits for M99 T11.

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0079 decision 3 (a): a GBC-only `reflect.Func[a]`, an exclusive, non-Copy, non-Send borrow of a function value, made by the compiler only at a call of a library function with a `reflect.Func` parameter and dead when that call returns; arguments are owned values moved in and lent per call; function types with a borrowed result or a func parameter cannot be passed; no public `Value.Call`.
- 2026-12-09 (planning, delegated): 0079 decision 1: `DeepEqual` with Go's rules over borrowed `any`s; `rc`/`arc` handles and opaque kinds compared by identity.
- 2026-12-09 (planning, delegated): 0079 decision 2: library code (quick's generator, gob's decoder, rpc's reply path) builds values in GBC syntax over `MutValue`/`New`/`Set` (0057), only creatable types; no dependency on M92.
- 2026-12-09 (planning, delegated): 0079 decision 4: quick keeps Go's algorithm and messages; `quick.Value` and `Generator.Generate` return an owned `any`; the translator rewrites `return reflect.ValueOf(x)` in `Generate` and `Config.Values` functions.
- 2026-12-09 (planning, delegated): split: 0079 decisions 5-8 (gob registry and caches behind mutexes, the `rpc.Conn` interface with shared methods, mutating-receiver rpc methods reported at `Register`, owned client replies and a shared `*Call`, jsonrpc) go to M107-gob-net-rpc; `HandleHTTP`/`DialHTTP` wait for M101's `Hijacker`.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0079 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
