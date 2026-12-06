# Progress: M85-out-of-scope-packages

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on the merge (d9efb41) plus the lowered-reflect fix (7bc40a0); plan in plans/done/ with a retrospective.

All tasks T1-T3 done (2026-12-05); design 0064 implemented. Left for
the coordinator: full `make check` on the merged tree (stdlib/lower and
stdPkgs lists also touched by M70/M72: re-run `go run ./stdlib/lower`
and `go run ./scripts/stdcov` after merging), and the close-out.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): ten packages rejected with a reason and an alternative (0064 decision 2); crypto/fips140, runtime.GC, runtime/debug.FreeOSMemory/SetGCPercent stubbed; weak's equivalent is //gbc:weak; unique stays rejected.
- 2026-12-05 (planning, delegated): an import of a rejected package is an error even if unused (blank imports have side effects).
- 2026-12-05 (planning, delegated): runtime.SetFinalizer/AddCleanup/KeepAlive get by-design messages; KeepAlive is not stubbed (its any parameter would move the value).
- 2026-12-05 (planning, delegated): debug.SetGCPercent returns -1 (collection disabled), not Go's previous setting; documented as a divergence.

- 2026-12-05 (T1): the table lives in a new package internal/stdscope, shared by the loader, the checker and scripts/stdcov; the corpus classifier reports these as blocked:by-design:<pkg>.
- 2026-12-05 (T3): stdcov no longer counts unsafe as "built into the compiler" (the compiler rejects it); it is listed out of scope by design.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Read the survey, 0014, gbc_vs_go §10, stdcov and the loader's Missing messages; wrote 0064, the plan and tasks T1-T3.

### Session 2: 2026-12-05, implementation (T1-T3)
- T1 (3f300dd): internal/stdscope, loader and checker diagnostics, fail fixtures (Go and GBC syntax), corpus classifier.
- T2 (4601bbc): runtime.GC, runtime/debug (FreeOSMemory, SetGCPercent), crypto/fips140; run fixtures; lowered; sanitize.
- T3: stdcov "Out of scope by design" section and tests; stdlib-coverage.md regenerated; gbc_vs_go §10, testing counts, 0064 implemented.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
