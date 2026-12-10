# Progress: M81-html-template-expvar-suffixarray

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0080 accepted, tasks written). No task started. Next ready tasks: T1 (index/suffixarray), T2 (text/template node store). T5 (expvar) needs M94 T7 (`sync.Map`) and M80's `//gbc:shared arc` task done; T6 (`expvar.Func`) needs M82 T4.

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0080 decision 3 (a): expvar's `*Int`, `*Float`, `*String`, `*Map` are `arc` handles of Sync values through 0076's library-only `//gbc:shared arc` directive (the cross-plan decision); `Map.Get` returns another handle.
- 2026-12-09 (the human, soundness): 0080 decision 5 (B): one owned html/template set for now; the `New` method, `Lookup` and `Templates` are not provided; handles later. The draft's handle task is dropped.
- 2026-12-09 (the human, soundness): `expvar.Func` takes static function values (0081 decision 4 (a)): named functions and capture-free literals; task T6, after M82 T4.
- 2026-12-09 (planning, delegated): `suffixarray.New` copies its data; `ints` owned with a wide flag, views local (0080 d1, d2).
- 2026-12-09 (planning, delegated): expvar's registry is `sync.Map` plus an rwmutex-guarded key list; `cmdline`/`memstats` concrete Vars; `Var.String` with a shared receiver; `runtime.MemStats` from GBC's allocator counters, GC fields zero (d4).
- 2026-12-09 (planning, delegated): html/template escapes once under an rwmutex's write lock and executes under read locks (d6).
- 2026-12-09 (planning, delegated): the escaper is ported onto GBC's node store, moved to `internal/tmpltree`; escaper functions via an internal interface value (d7).
- 2026-12-09 (planning, delegated): `Funcs` stays unsupported in both template packages; a follow-up after M79 and M82 T4 (d8).
- 2026-12-09 (planning, delegated): the draft's split option (expvar in its own plan) not taken.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0080 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
