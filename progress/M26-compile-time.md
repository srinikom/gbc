# Progress: M26-compile-time

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning session: plan and design 0027 approved; no task started.
- **Next action:** T1 (baseline measurements and the docs/limitations.md correction).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): cache runtime/stdlib objects and compile units in parallel; shrinking emitted C is not in M26.
- 2026-11-16 (planning, human): the borrow checker's loan-dataflow rework is dropped; T1 corrects the stale numbers instead.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Measured (gcc 11, x86-64): `textproc` 0.04 s in `gbc emit-c`/`check`, 0.95 s `gbc build`; gcc alone on its 260 KB of C: 0.38 s `-O0`, 0.57 s `-O1`, 0.89 s `-O2`. `fib` builds in 0.16 s; the runtime headers are 108 KB.
- Generated 5000-line single-function programs (scratchpad, Python generator): `gbc check` 0.18 s with short-lived references, 0.50 s with 1250 references live to the end; `emit-c` 0.17 s producing 1.1 MB of C; gcc `-O2` 10.1 s. docs/limitations.md's "4.5 s" is stale.
- Wrote 0027, the plan and five tasks; approved.
