# Progress: M52-gbc-test

## Current State  (rewritten each session)
- T1 done (d10812c): API scope in 0040. T2 done (7a4afef): test file selection (gofiles.Tests).
- T3 blocked, decision needed (Blockers): go test's output names the file:line of each t.Error/t.Fatal call (skipping t.Helper frames); GBC has no way to get a caller's position. T4-T11 depend on T3 (directly or through T4), so M52 waits for the decision.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 (review Q9).
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.
- 2026-12-04 (human, answering T3's decision needed): caller positions come from a compiler-supplied call site (like Rust's #[track_caller]): the testing reporting methods, and functions that call t.Helper(), receive a hidden call-site argument. T3 unblocked.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none; T3 decided by the human 2026-12-04, see Decisions)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: scope recorded (d10812c).
- T2: test file selection (7a4afef); T3 blocked (decision needed: caller positions).
