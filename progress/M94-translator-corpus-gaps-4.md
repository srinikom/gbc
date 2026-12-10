# Progress: M94-translator-corpus-gaps-4

## Current State  (rewritten each session)
T1 (`sync.Once`, 0072 1a/1b) done 2026-12-09: GBC type `once[T]` (`sync.Once` = `once[struct{}]`, `Do`, `Get`) in checker, IR, codegen; translator `oncefields.go` moves the fields a Once field's `Do` functions write into a `once[G]` cell. lazyregexp is `ok`; module, sumdb, gosumcheck, errgroup have new next blockers (below and docs/ecosystem.md "M94 re-runs"). Not done in T1: local `sync.OnceFunc`/`OnceValue`/`OnceValues` (plan change request below). Next ready task: T2 (1c zero-value reads; errgroup, sumdb, backoff).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0072 accepted except 1b/1c, 5 and 12 (the human's); decided: 9 (B) a `zeroable` constraint for type-parameter zero values; 10 (A) generic errors.As forwarders, no run-time target; 13 (A) dirhash keeps indexes, not borrowed pointers, in its map.
- 2026-12-09 (planning, delegated): tasks blocked on a human decision are marked `blocked` so the session protocol skips them; T1's decision-free part (1a, local Once and Do without field writes) waits with it to keep T1 whole.
- 2026-12-09 (the human, soundness): 0072 decision 1 (C): fields written only inside `Do` (or while the value is built), read after `Do` on the same value; a zero-initialized field may be read before `Do` and reads its zero value until `Do` finishes. Decision 5 (B): `sync.Map` stores values as arc handles, `Load` returns a shared handle; (A) (plain values copied out) for value types that cannot be shared. Decision 12 (B): `append(s[:i], s[j:]...)`, the nested-append insert and `s[:hi]` are in-place delete/insert/truncate on a slice the function owns, any element type; removed elements freed exactly once; growing past len stays rejected.

- 2026-12-09 (T1, implementation): the cell's reads go through a second method `o.Get()` (a `ref[T]` after an acquire of the done word, panicking when it is not set) instead of `Do` returning `ref[G]`: the translator only calls it where a `Do` dominates (never fails there), and it keeps `once[T]` sound in GBC syntax without the dominance analysis. `Do` from its own function panics (checked lock) where Go deadlocks. Recorded in 0072's implementation notes.
- 2026-12-09 (T1, implementation): stricter than 1 (C) where the analysis is narrower, never more permissive: only the composite literal counts as construction (a constructor's later write is rejected); methods called from a `Do` function that touch the group on the same receiver are rejected (not threaded the group); calling a func field inside `Do` counts it as written (errgroup's `cancel` joins the group; T2 revisits); a method returning a group field's data of its receiver borrows the receiver (as `//gbc:result borrows(r)`).

## Blockers
- (none; the human's decisions recorded 2026-12-09)

## Log
- 2026-12-09: plan re-scoped from M96, design 0072 and tasks written, approved under delegation.
- 2026-12-09: the human decided 0072 1 (C), 5 (B), 12 (B); T1, T2, T7, T18 back to todo.

- 2026-12-09: T1 done. `once[T]`/`sync.Once` (types, IR `once.do`/`onceget`, codegen), translator once groups (`oncefields.go`, `onceResult` in resultborrows.go, group fields read-only for modes), fixtures run/once_fields (gocompat), fail/once_fields, gbcsyntax/run/once_cell, gbcsyntax/fail/once_cell{,_types}, translate/once_fields; sync_types' `sync.Once` line now checks `sync.Cond`. Corpus: lazyregexp blocked:translate -> ok; gosumcheck blocked:stdlib:flag.Usage -> blocked:translate (sumdb's Once fields come first). Next blockers: module `module.go:313` deferred closure wrapping the named result err (no plan); sumdb `SetTileHeight` writing a once-set field before `Do` (rejected by 0072 1; needs a decision) then helpers reading the group in and after `Do` (T2); errgroup `Wait` reading `g.cancel`/`g.err` after `wg.Wait()` (T2, 1c); backoff unchanged (T11 first). Note: `make sanitize RUN='a$|b'` loses the `$` in make; run `GBC_SANITIZE=1 go test ./internal/driver -run ...` directly.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- Outcome 2026-12-09 (planning, delegated): the three T1 requests below are recorded in the plan's "Plan changes": OnceFunc family moved out (limitation), T21 added, sumdb's pre-Do setters await the human's soundness decision.
- 2026-12-09 (T1): move "local OnceFunc/OnceValue/OnceValues" out of T1 (to a later task or a limitation). Go's `OnceFunc`/`OnceValue` re-panic with the first panic's value on every later call; keeping it needs the `any` panic value stored and cloned, which GBC cannot do for arbitrary values; no T1/T2 corpus package uses them on locals. T1 leaves them rejected with an updated message.
- 2026-12-09 (T1): new cause without a plan: x/mod/module's deferred closure wrapping a named error result (`defer func() { if err != nil { err = &E{Err: err} } }()`): "cannot move captured variable err out of a borrowing closure". Repro: scratch m94-t1/m1 (same shape as the M18 named-results deferred closures).
- 2026-12-09 (T1): sumdb's `SetTileHeight`/pre-`Do` setters of a once-set field are rejected under every option of 0072 1; unblocking sumdb needs a design decision (a setter allowed while no `Do` has run is a run-time state check, not a static rule).
