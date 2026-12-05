# Progress: M33-guard-regions

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; 0017 amended. Next: T1.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): no new design doc; amendment to 0017 (runtime-only change).
- 2026-12-05 (planning, delegated): probe once in gbc_sched_init; GBC_STACKGUARD=auto|mprotect|madvise forces a path; GBC_STATS=1 reports it.
- 2026-12-05 (planning, delegated): the performance bar is a separate task (T2), blocked until a Linux >= 6.13 machine is available.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote the 0017 amendment, the plan and tasks; moved the plan to plans/active/.
