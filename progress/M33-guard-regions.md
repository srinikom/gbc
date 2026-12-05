# Progress: M33-guard-regions

## Current State  (rewritten each session)
- T1 done: start-up probe, guard regions with mprotect fallback, `GBC_STACKGUARD=auto|mprotect|madvise`, `GBC_STATS` report; tests for the probe and both overflow paths; sanitize/tsan green; docs updated.
- T2 blocked: needs a Linux >= 6.13 machine (the reference machine runs 6.8, where MADV_GUARD_INSTALL returns EINVAL). The guard-region path is untested on real hardware.
- Left for the coordinator: full `make check` on merge. Close-out waits for T2 (or a plan change dropping it).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): no new design doc; amendment to 0017 (runtime-only change).
- 2026-12-05 (planning, delegated): probe once in gbc_sched_init; GBC_STACKGUARD=auto|mprotect|madvise forces a path; GBC_STATS=1 reports it.
- 2026-12-05 (planning, delegated): the performance bar is a separate task (T2), blocked until a Linux >= 6.13 machine is available.
- 2026-12-05 (T1): if madvise fails for one stack after a successful probe, that stack falls back to mprotect (no fatal error).
- 2026-12-05 (T1): madvise added to TestNoGCDependencies' allow-list (libc, documented there); strcmp avoided (gbc_cstr_eq with strlen/memcmp) rather than widening the list further.
- 2026-12-05 (T1): unknown GBC_STACKGUARD values mean auto.
- 2026-12-05 (T1): T1 commit 672751e.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- T2: no Linux >= 6.13 machine available (reference machine: Linux 6.8.0). Cannot measure daisy vs Go, the M25 table, or > 32 000 live goroutines with guard regions; cannot exercise the madvise path at all.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote the 0017 amendment, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, implementation (T1, T2)
- T1: runtime/gbc_rt.h probe and guard paths; TestSchedStackGuard + testdata/sched/stackguard.go; fixture sched_overflow_mprotect; docs. strace on 6.8: one madvise(..., 102) = EINVAL, then mprotect per stack.
- First TestNoGCDependencies run failed (madvise, strcmp unlisted): fixed as recorded in Decisions.
- make sanitize / make tsan RUN='TestRunFixtures/(sched_|conc_)|TestSchedStackGuard|TestSchedStress' ok after the final runtime edit.
- T2 set to blocked (no 6.13 kernel).
