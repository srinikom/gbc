# Progress: M37-gobyexample-translator

## Current State  (rewritten each session)
- T1 done (dd95cce): Go by Example corpus with manifest; make gobyexample. Next: T2 (translator bugs: -rc splice, time.Time printing).

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 (T1): manifest statuses ok/unordered/shape/wrong/rejected/go-fails/no-main with args=/stdin=/flags= options instead of ok-args/ok-exit (both binaries run directly, so exit codes compare exactly); map-ranging and job-assignment examples compare unordered/by shape.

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
