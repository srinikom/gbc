# Progress: M24-borrowing-generics

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning session: plan and design 0026 approved; no task started.
- **Next action:** T1 or T3 (both ready). T4 waits for M23 T1.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): lifetime parameters on generic declarations; type arguments stay owned; borrowed type arguments not planned (0026 decisions 1-2).
- 2026-11-16 (planning, human): constraints that refer to type parameters are in M24 (0026 decisions 5-6).
- 2026-11-16 (planning, human): generic function values (M28) and generic sort/slices library code (M29) split into their own queued plans.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed `gbc check` on a scratch program: generic interface `Lesser[T]` declares fine; `[T Lesser[T]]` and `[S ~[]E, E cmp.Ordered]` give "constraints that refer to type parameters are not supported"; `[T any, a lifetime]` gives "a declaration cannot have both type parameters and lifetime parameters".
- Wrote 0026, the plan and five tasks, and the M28/M29 drafts; approved.
