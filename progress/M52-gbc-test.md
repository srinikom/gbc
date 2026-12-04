# Progress: M52-gbc-test

## Current State  (rewritten each session)
- T1 done (d10812c): API scope in 0040. T2 done (7a4afef): test file selection (gofiles.Tests).
- T3 blocked, decision needed (Blockers): go test's output names the file:line of each t.Error/t.Fatal call (skipping t.Helper frames); GBC has no way to get a caller's position. T4-T11 depend on T3 (directly or through T4), so M52 waits for the decision.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 (review Q9).
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- 2026-12-04, T3, decision needed: caller positions. `go test` prints each message as `    file_test.go:12: msg`, at the line of the t.Error/t.Errorf/t.Fatal/t.Log call, or of the nearest caller not marked with t.Helper(). T1's scope includes Helper and go test's output format, and T3's acceptance is a differential test against that format. GBC has no runtime.Caller and no unwinder, and adding one is a language or codegen design question. Options:
  (a) a compiler-supplied call site, like Rust's #[track_caller] or C's __FILE__/__LINE__. The testing methods (and functions calling t.Helper) get a hidden position argument. It is cheap and deterministic, but needs a directive or attribute in the language, in a 0009/0014-style proposal. Helper chains would need every helper to forward its own call site, so a helper becomes "track caller" automatically when it calls t.Helper();
  (b) runtime unwinding through the #line debug info (backtrace() plus a DWARF line table read at run time). It works for any call, but needs libunwind/libbacktrace (a new dependency, so the GC audit applies), is fragile under -O2 inlining, and has no position under -release;
  (c) no positions: messages print without file:line. This diverges from go test, and T3's acceptance would need changing.
  Recommendation: (a). Until a decision, T3 stays blocked; T2 is done.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: scope recorded (d10812c).
- T2: test file selection (7a4afef); T3 blocked (decision needed: caller positions).
