# Progress: M22-go-compat-gaps

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning session: plan and design 0024 approved; no task started.
- **Next action:** T1, T2, T4 and T5 are ready (no deps); start with T1.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): no `...mut T` syntax; the translator maps element-writing Go variadics to a `mutview[T]` parameter (0024 decision 6).
- 2026-11-16 (planning, human): `%T` prints GBC spelling for GBC-only types (0024 decision 2).
- 2026-11-16 (planning, human): `%#v` is in scope; nested boxes print as `&main.P{…}` (0024 decision 4).
- 2026-11-16 (planning, human): several plans may be active at once, ordered by priority (AGENTS.md session protocol step 1).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed the four gaps against `gbc run`, `gbc translate` and `go run` (scratch programs): all rejected as 0024's motivation table shows; the translator rejects `fmt.Println(pair())` and turns an element-writing variadic into an owned `[]T`, so `scale(2, s...)` moves `s`.
- Wrote 0024, revised the plan and tasks (the `...mut T` proposal tasks replaced by T5, %#v split into T3); approved.
