# Progress: M63-shared-waitgroup

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on the merge (d9efb41) plus the lowered-reflect fix (7bc40a0); plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation; design 0060 accepted (delegated). T1, T2, T3 done (sync.CountingWaitGroup; translator for field, pointer and package-level WaitGroups; corpus re-run: no package blocked:waitgroup). On main 8c94cce. All tasks done; next: close-out in a planning session (full make check: coordinator, on merge).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): a new type sync.CountingWaitGroup rather than a position-dependent second mode of sync.WaitGroup (0060 decision 1).
- 2026-12-05 (planning, delegated): structs holding a WaitGroup are shared through arc[T] without a lock, inferred from the type declaration (0060 decision 5); //gbc:shared sync on such a type is a directive error (Wait under the lock would deadlock).
- 2026-12-05 (planning, delegated): go p.M(args) on an arc-shared handle becomes go func() { p.M(args) }() only when the arguments are constants, variables or field selections (0060 decision 6).
- 2026-12-05 (planning, delegated): Go's WaitGroup misuse panics are not reproduced (class 1 difference, 0060 decision 2).

- 2026-12-05 (T1, implementer): defer of a counting WaitGroup's methods is supported (defer wg.Done() is Go's idiom): the receiver is borrowed at the defer statement; other sync methods stay non-deferrable.
- 2026-12-05 (T1, implementer): a go statement calling a sync method (go wg.Wait(), go mu.Lock()) is now an error[unsupported] ("wrap the call in a function literal") instead of reaching the IR.
- 2026-12-05 (T1, implementer): the adversarial cases live in gbcsyntax/fail/counting_waitgroup_types.go, not adversarial_gbc.go: they are type-phase (lifetime) errors, which would stop that file's borrow-phase cases.
- 2026-12-05 (T2, implementer): go h.M(args) becomes go func(_gh arc[T], _ga1_ A1, ...) { _gh.M(_ga1_, ...) }(h, args...) (receiver and arguments as parameters, evaluated at the go statement, cloned by the repair), not a capturing literal: the repair cannot see captures of a literal that only exists in the output.
- 2026-12-05 (T2, implementer): sync.WaitGroup itself is an arc type (rcTypes + arcTypes), so *sync.WaitGroup reuses the -rc handle machinery; arc types are excluded from stdPtr (library pointers by value).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found (not fixed)
- Checker (found by the T3 corpus run, not M63 code): internal compiler error, nil pointer dereference in types.(*checker).conversion (internal/types/call.go:406) while checking a const declaration, during translation of github.com/oklog/ulid/v2/cmd/ulid (gbcCheck of the translated ulid package). Caught and reported as error[translate]; the manifest status (blocked:translate) is unchanged. Not reproduced in isolation.
- Translator (pre-existing): `//gbc:clone` above `return errors.New(g.msg)` (or `return g.err`) where the field is guarded by a mutex (`g.mu.Lock(); defer g.mu.Unlock()`) is not applied: the error still says "cannot move out of g.msg, which is behind a lock guard ... add //gbc:clone above line N". Reproduced without WaitGroups (a plain mutex-guarded struct). Maintenance fix candidate.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read 0010, 0016, 0043 decision 7, 0046, the runtime WaitGroup and the translator's rc machinery; design 0060 written; plan approved under delegation and moved to plans/active; tasks T1-T3 written.

### Session: 2026-12-05, implementation
- T1: sync.CountingWaitGroup (Kind CountWG; cwg.* builtins; gbc_cwg runtime); GBC-syntax run fixtures (pool behind arc, global, waiters, reuse, negative counter) and fail fixtures; sanitize/tsan/stress green.
- Rebased onto main 8c94cce (M90/M64/M87): conflicts in ROADMAP.md (regenerated) and docs/testing.md (recounted: 46 run, 98 fail, 775 annotations).
- T2: translator countingwg.go; gocompat fixtures counting_wg_pointer/fields; translate golden countingwg; five translate fail fixtures; sanitize/tsan green.
- T3: corpus re-run; errgroup and semaphore tests move from waitgroup to translate (no package blocked:waitgroup); syncmap tests to reflect-setter (M64 drift); manifest and docs/ecosystem.md updated; re-run green.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
