# Progress: M69-complex-numbers

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0053 accepted (delegated).
- Next: T1 (language core).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): complex64 left out: GBC has no float32 and real(complex64) is a float32 (0053 decision 2). This deviates from the human's review, which listed both types; reported for the human.
- 2026-12-05 (planning, delegated): multiplication by Go's formula in a runtime inline, not C's Annex G `*` (GCC's __muldc3 recovers infinities where Go yields NaN).
- 2026-12-05 (planning, delegated): the math functions math/cmplx needs are libm externs like the rest of GBC's math; finite results compared within a few ulps in the differential test.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read the survey entry, the checker's numeric types, codegen, fmt runtime and strconv; GBC has no float32, so complex64 is deferred. Design 0053 written; plan approved and moved to plans/active; tasks T1-T6 written.
