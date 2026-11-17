# Progress: M29-generic-stdlib

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning: plan approved and activated.
- **Next action:** T1 (the swap idiom); depends on M28 being done for comparators passed as instances.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): Go's swap idiom is an in-place exchange for any type; Go's sort algorithms ported (ties match Go, stability change); generic code within 10% of the built-ins or the built-in stays (0030, accepted).
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed: `f := Show[int]` rejected ("generic function values are not supported"); a generic insertion sort rejected at `s[j], s[j-1] = s[j-1], s[j]` (moves out of a view for a type parameter); perf blocked (`kernel.perf_event_paranoid` = 4).
- Wrote the plan and tasks (and design 0029/0030 for M28/M29); approved by the human.
