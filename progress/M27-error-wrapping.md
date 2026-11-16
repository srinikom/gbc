# Progress: M27-error-wrapping

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning session: plan and design 0028 approved; no task started.
- **Next action:** T1 (`%w`).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): `errors.As[T](&err)` returns `(ref[T], bool)` like a borrowing comma-ok assertion; the translator rewrites Go's `errors.As(err, &target)` (0028 decisions 5-6).
- 2026-11-16 (planning, human): one `%w` per `Errorf`; multiple `%w` and `errors.Join` rejected (0028 decision 1).
- 2026-11-16 (planning): "nothing wrapped" is a reference to a nil error (a nil field or the runtime's static nil error), mirroring the static zero value of failed comma-ok assertions (0005).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Read 0005 (failed borrowing comma-ok assertions refer to a static zero `T`) and 0014 (no `Unwrap` chains because interface methods could not return borrows, lifted by M10).
- Wrote 0028, the plan and five tasks; approved.
