# Progress: M60-deferred-refs-and-guards

## Current State  (rewritten each session)
- Plan approved under the delegation (2026-12-05); design 0047 accepted.
- T1 done (00d959d): references and views declared before assignment are inferred (declrefs.go).
- T2 done (3ef332d): the gbcsyntax declared-without-value cases moved to Go fixtures.
- T3 done (9fc0a40): nested defer Unlock and inferred-mutex re-entry are errors; guard names out of messages.
- T4 done (975033b): //gbc:locked mu helpers (locked.go).
- T5 done: docs (limitations, testing counts, 0016/0040/0047).
- All tasks done. Next: close-out in a planning session; the coordinator runs full make check (and make sanitize/tsan for locked_helpers, declrefs) on merge.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): inference from the assignments, no //gbc:ref directive; mixed borrow/owned paths are an error (0047 decisions 1-3).
- 2026-12-05 (planning, delegated): M33 (stack guard pages) is unrelated; extend the sync.Mutex region mapping with //gbc:locked mu (0047 decision 5).
- 2026-12-05 (planning, delegated): the inferred-mutex re-entry deadlock and the nested defer Unlock become compile-time errors (0047 decisions 6, 7).
- 2026-12-05 (planning, delegated): GBC library guard APIs (mutex[T] values, LockChecked, cell, Borrow/BorrowMut, rwmutex in arc) stay GBC syntax; borrowing structs declared without a value left to a later plan.
- 2026-12-05 (planning, delegated): the never-locked //gbc:guards mutex was fixed as maintenance (02a8ba8); nothing left here.
- 2026-12-05 (T1): a parameter, another candidate and a //gbc:result borrows call count as borrows; any assignment the translator cannot classify leaves the variable Go's type (no mixed error then).
- 2026-12-05 (T3): the re-entry check for a field mutex follows only methods on the region's receiver (always the same value, so no false positive on another value); package-level and local mutexes follow every call (one value).
- 2026-12-05 (T3): a //gbc:locked helper's defers are checked too (they run while the caller holds the lock).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Probed the translator: `var q *int; q = &x` is a type error; the Locked-helper idiom deadlocks with an inferred mutex (Go prints the value); `defer mu.Unlock()` in an `if`/loop releases at the block's end. Wrote 0047, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, implementation (T1)
- declrefs.go: candidates planned once, modes per inference round, rewrites in generate; effects of the borrowed sources follow the candidate. Fixtures: translate/declrefs.go, run/declrefs.go (gocompat), fail/declrefs.go, translate/fail/declrefs_{mixed,kept}.go, four adversarial cases.
- Driver fixture tests on the T1-only tree ok (167.5 s).

### Session: 2026-12-05, implementation (T2)
- Moved 8 annotations' cases from four gbcsyntax fail files to Go (fail/declrefs, adversarial, lifetimes, views); recounted docs/testing.md.

### Session: 2026-12-05, implementation (T3)
- mutex.go (nested defer Unlock), heldlocks.go (re-entry), guardnames.go (messages). Fixtures translate/fail/held_locks.go, fail/guards_borrow.go. Tests on the T3-only tree: translate ok (299 s), driver fixtures ok (184 s), gosrc ok (226 s; first run failed to link with the linuxbrew cc in PATH, passes with /usr/bin first).

### Session: 2026-12-05, implementation (T4)
- //gbc:locked (directive catalog, locked.go): hidden guard parameter, call-site checks. Fixtures run/locked_helpers, translate/locked_helpers, translate/fail/locked_bad, locked_result, two adversarial cases. directive, translate, driver fixture and gosrc tests ok. Limitation: a helper cannot return a borrow into guarded data.

### Session: 2026-12-05, implementation (T5)
- limitations.md, testing.md counts, 0016/0040 cross-references, 0047 marked implemented. gofmt, go vet ./..., roadmap check ok.

### Session: 2026-12-05, rebase onto main edeeb37
- Rebased T1-T5 onto main (M41, M56, M57, M59, M61 merged); conflicts in generate.go/translate.go (kept both: genCapRenames + genDeclRefs, planSyncCaptures + planDeclRefs), fail/adversarial.go (both sides' cases), docs (main's text plus M60 descriptions, recounted: run 148, fail 71 / 335, gbcsyntax/fail 71 / 538, translate 58, translate/fail 63 / 273). gofmt, go vet ./..., roadmap check ok; go test ./internal/translate ./internal/gosrc ./internal/directive ok; driver 'FailFixtures|TestRunFixtures|GoCompat' ok, 408 subtests PASS, 0 FAIL; make sanitize RUN='TestRunFixtures/(locked_helpers|declrefs)' ok; make tsan RUN='TestRunFixtures/locked_helpers' ok.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
