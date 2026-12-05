# Progress: M61-translator-corpus-gaps

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0043 accepted (delegated).
- T1 (not-addressable) done: no not-addressable error left in the corpus. Next: T2 (fmt-interface).
- Baseline corpus run (2026-12-05, before any task): matches `ecosystem/manifest.txt`; translator rejections as in docs/ecosystem.md (not-addressable 21 pkgs/43, fmt-interface 17/121, global-mutation 12/35, nil-reference 8/90, errors-as 7/7, string-bytes 6/58, waitgroup 6/18).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): all eight classes designed in 0043; mechanical: not-addressable, errors-as, string-bytes, sentinel re-export.
- 2026-12-05 (planning, delegated): fmt-interface by implicit boxing of every type with a value descriptor (amends 0019 decision 4), not by extending the M37 `_show` helpers: only the run-time descriptor can follow values through `[]any` forwarding and interface-to-interface conversions.
- 2026-12-05 (planning, delegated): global-mutation translates only variables written by one `init` alone (combined initializer); writes after initialization stay rejected (soundness decision, Blockers).
- 2026-12-05 (planning, delegated): nil-reference folds comparisons of never-nil references to constants; nil-able references are out of scope.
- 2026-12-05 (planning, delegated): waitgroup translates Add(1)/Add(n)-before-a-loop with a last or deferred Done to wg.Go; shared WaitGroups stay rejected (soundness decision, Blockers).
- 2026-12-05 (planning, delegated): M45 folded in as T8: sentinel initialisers only (errors.New, fmt.Errorf per 0028, another sentinel); 0013's order; 0014 and 0028 amended.

- 2026-12-05 (T1, implementer): a borrowed temporary in a switch case expression is no longer hoisted before the switch (Go evaluates it only when the earlier cases fail): rejected instead, like a for post statement.
- 2026-12-05 (T1, implementer): nested hoisted temporaries are declared innermost first, then in source order (fixes `_t1 := f(&_t2); _t2 := ...`).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- **Decision needed (soundness), global-mutation (0043 decision 3).** Package-level variables written after initialization outside a mutex pattern (`func SetClock(c Clock) { clock = c }` in samber/lo/internal/xtime, uuid's `clockSeq`/`nodeID`, test setup assigning globals, `flag.BoolVar(&global, ...)` in toml's tomlv). Options: (a) keep rejecting (current; chosen for M61); (b) an automatic guard mutex locked by every access of the variable (sound, but changes blocking behaviour and deadlocks on re-entry, e.g. a method of the guarded value that reads the variable again); (c) a `//gbc:` directive asserting the variable is only used by one goroutine (unchecked: a data race GBC cannot detect). (b) and (c) need the human.
- **Decision needed (soundness), waitgroup (0043 decision 7).** A `sync.WaitGroup` stored in a struct or passed by pointer and shared with goroutines (`errgroup.Group.wg`, `singleflight`'s `call.wg`). Its goroutines are not scoped by any local GBC can see, so their borrows cannot be bounded. Options: (a) keep rejecting (current; chosen for M61); (b) a counting WaitGroup type whose goroutines may not borrow (only `go` statements, which already cannot), shared through `arc` (new type and translation of the struct to shared ownership); (c) accept `Add`/`Done` anywhere (unsound: goroutines could outlive borrowed data). (b) is a language decision for the human.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Corpus re-run with diagnostics; every site of the eight classes read; design 0043 written; plan approved under delegation and moved to plans/active; tasks T1-T9 written.

### Session: 2026-12-05, implementation
- T1: temporaries in conditions and initializers (condhoist.go); corpus: 9 packages moved off not-addressable.
