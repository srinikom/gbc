# Progress: M29-generic-stdlib

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 done (swap idiom).
- **Next action:** T2 (slices as a generic GBC package). Note: 0030 decision 5 measures with `-release`, which is M26 T5 (blocked behind M26 T3's plan change request); until it exists, use the equivalent one-file build (`gbc emit-c` + `cc -O2`) and say so in the evidence.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): Go's swap idiom is an in-place exchange for any type; Go's sort algorithms ported (ties match Go, stability change); generic code within 10% of the built-ins or the built-in stays (0030, accepted).
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): the swap idiom is a new IR statement, Swap{A, B}, rather than a pair of moves: the borrow checker sees an in-place update of each place (initialized, writable, no conflicting loans), so element places need no move-out exception. Copy types use it too (same result as Go).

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

### Session: 2026-11-16, implementation (T1)
- ir.Swap through lowering, borrow checker, panic analysis, closure capture modes and codegen; fixtures run/swap_idiom (Go twin), run/swap_idiom_copy (gocompat), fail/swap_idiom, fail/swap_idiom_types; gbc_vs_go move table.

