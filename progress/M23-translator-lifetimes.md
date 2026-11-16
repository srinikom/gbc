# Progress: M23-translator-lifetimes

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning session: plan and design 0025 approved; no task started.
- **Next action:** T1 (tokenize: borrowing structs for slice fields); T4 is also ready.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): one lifetime parameter per translated struct (0025 decision 1).
- 2026-11-16 (planning, human): mixed-ownership and nil-able fields are rejected with a diagnostic; no automatic `-rc` (0025 decision 5).
- 2026-11-16 (planning, human): elided signatures for pointer-returning functions; named lifetimes only where needed (0025 decision 3).
- 2026-11-16 (planning, human): nil-able element-pointer results become `(int, bool)` index results (0025 decision 4). An earlier `(ref, bool)` suggestion was withdrawn: the callee has no valid reference to return with `false`.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed `gbc translate` on `bench/go/tokenize.go` (5 rejections: sub-slice/pointer results and struct literals holding `buf[:]`/`lens[:]`) and on a scratch program (`find` returning `&xs[i]`/`nil`, `Server{cfg: &cfg}`): both rejected with "pointers into a value's storage cannot outlive a borrow".
- Wrote 0025, the plan and six tasks; approved.
