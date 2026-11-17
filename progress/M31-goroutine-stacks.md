# Progress: M31-goroutine-stacks

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning: plan approved and activated.
- **Next action:** T1 (perf diagnosis; needs perf access).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): profile the chunked-stack regression with perf first (human enables kernel.perf_event_paranoid <= 2), then chunked mapping and/or per-worker reuse; bar daisy <= 0.15 s, others within 5%.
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
