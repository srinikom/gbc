# Progress: M26-compile-time

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 done (9ea8f9e).
- **Next action:** T2 (split runtime into a hot-path header and an out-of-line rt unit; one C unit per package with a shared per-program header).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): cache runtime/stdlib objects and compile units in parallel; shrinking emitted C is not in M26.
- 2026-11-16 (planning, human): the borrow checker's loan-dataflow rework is dropped; T1 corrects the stale numbers instead.

- 2026-11-16 (T1): the generated large-function programs are committed as bench/bigfunc_gen.py (the planning session's generator was a scratch file); its programs are simpler than the planning ones (585 KB of C, gcc 0.43 s, vs 1.1 MB and 10 s), so both numbers are recorded.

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

### Session 2: 2026-11-16, implementation (T1)
- Baseline: `go test ./internal/driver -count=1` 143.5 s / 143.9 s wall, 254 s user, 20 s sys (9e336c8, 8 CPUs).
- Compile-time table in docs/performance.md; limitations and gbc_vs_rust corrected.
