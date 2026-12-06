# Progress: M85-out-of-scope-packages

## Current State  (rewritten each session)
Plan approved under the human's delegation (2026-12-05); design 0064
accepted. Next: T1.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): ten packages rejected with a reason and an alternative (0064 decision 2); crypto/fips140, runtime.GC, runtime/debug.FreeOSMemory/SetGCPercent stubbed; weak's equivalent is //gbc:weak; unique stays rejected.
- 2026-12-05 (planning, delegated): an import of a rejected package is an error even if unused (blank imports have side effects).
- 2026-12-05 (planning, delegated): runtime.SetFinalizer/AddCleanup/KeepAlive get by-design messages; KeepAlive is not stubbed (its any parameter would move the value).
- 2026-12-05 (planning, delegated): debug.SetGCPercent returns -1 (collection disabled), not Go's previous setting; documented as a divergence.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Read the survey, 0014, gbc_vs_go §10, stdcov and the loader's Missing messages; wrote 0064, the plan and tasks T1-T3.
