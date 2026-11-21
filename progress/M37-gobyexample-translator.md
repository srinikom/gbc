# Progress: M37-gobyexample-translator

## Current State  (rewritten each session)
- T1 done (dd95cce), T2 done (72464da; maintenance fix 49cc994), T3 done (40b23fa). Next: T4 (shared-callable closures, language change per 0032).

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 (T1): manifest statuses ok/unordered/shape/wrong/rejected/go-fails/no-main with args=/stdin=/flags= options instead of ok-args/ok-exit (both binaries run directly, so exit codes compare exactly); map-ranging and job-assignment examples compare unordered/by shape.
- 2026-11-21 (T2): epoch is rejected (diagnostic) rather than fixed: Go's Time.String needs M39's zones; any -> copyable strengthening added as a repair (exact: GBC still checks every instantiation), not behind -clone.
- 2026-11-21 (T2): the guard-release borrow bug was a GBC checker bug, fixed as maintenance (49cc994) rather than worked around in the translator.
- 2026-11-21 (T3): printing interface values holding by-value structs is translated via a _show_I helper only where exact (Println family, plain %v, type never also stored as *T, no pointer-receiver String/Error); everything else is rejected rather than printing GBC's &{...}.
- 2026-11-21 (T3): sorting-by-functions re-filed under M38 (its only remaining gap is the local type declaration).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-11-21, implementation (T1)
- Verified the snapshot against upstream (git clone, diff -r: identical at 294e508). TestGoByExample + manifest + make gobyexample; 6 full runs green. make check green.

### Session: 2026-11-21, implementation (T2)
- -rc splice, generic step helper, any -> copyable (constraints.go), time.Time printing rejected; checker fix 49cc994 (dropMayRead and landing-block init exclusion in loans.go). make check green.

### Session: 2026-11-21, implementation (T3)
- goroutine owned params, interface-parameter borrow, _show printing, library callback literal modes (callbacks.go), heap locals (heaplocals.go), addrMut generation. 4 run fixtures + 1 fail fixture. make check green.
