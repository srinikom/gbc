# Progress: M52-gbc-test

## Current State  (rewritten each session)
- T1, T2 done. T3 (7099e54), T4 (ac6540d), T5 (87716ed) implemented and tested; per-task make check running (2026-12-04), then their evidence.
- T6 blocked: decision needed (Blockers) on parallel subtests whose closures borrow the parent's frame. T7-T10 next; T11 needs M50 T11; T12 last.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 (review Q9).
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.
- 2026-12-04 (human, answering T3's decision needed): caller positions come from a compiler-supplied call site (like Rust's #[track_caller]): the testing reporting methods, and functions that call t.Helper(), receive a hidden call-site argument. T3 unblocked.
- 2026-12-04 (T3, implementer): call sites as decided: //gbc:callsite (stdlib functions and interface methods) adds a hidden ref[string] "file.go:line" parameter; //gbc:helper (t.Helper) makes the calling declared function pass its own call site on. A call-site function used as a value, or through an interface that does not mark the method, gets its declaration's position (0040 "The testing package and call sites").
- 2026-12-04 (T3, implementer): FailNow/SkipNow unwind by panicking with a sentinel the runner recovers; a test's own recover() therefore also stops them (Go's Goexit cannot be recovered). t.Cleanup takes an owning closure, so it cannot capture t. Recorded in limitations.
- 2026-12-04 (T4, implementer): the test build mirrors the module with symbolic links and marks the package directory (gofiles.TestMarker) so every loader includes its _test.go files; the runner is a generated main package with a Go twin (calls each test from a literal, so *testing.T is inferred mut) and a GBC twin. No overlay plumbing through translator, frontend and driver.
- 2026-12-04 (T4, implementer): -run patterns with / (subtests) are rejected with an error: matching subtest names needs regular expressions at run time, and GBC's standard library has no regexp package. Top-level names are matched with Go's regexp when the runner is generated. See Plan change requests.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-04 (T4): T1's scope lists `-run REGEXP (with / for subtests)` under T4. Subtest matching needs a regexp package in GBC's standard library (none exists); proposal: move subtest patterns to a task after a regexp package (or implement a regexp package as its own task). Until then gbc test rejects `/` in -run with a clear error.

## Blockers
- T6 (decision needed, 2026-12-04): Go resumes a parallel subtest (t.Run body calling t.Parallel) after the parent test function returns, but GBC's t.Run takes a borrowing closure `func(mut[T])` whose captures live in the parent's frame: running it later would be a use after free. Options: (a) when a t.Run literal calls t.Parallel(), the translator makes it an owning `*func(mut[T])` closure that must be Send, with captures moved or cloned into it (Go's table-driven `tc := tc` pattern fits; a capture used after the Run call is an error); (b) parallel subtests run to completion inside Run (no concurrency; -v output lacks Go's PAUSE/CONT order), with only top-level parallel tests (declared functions, no captures) run concurrently; (c) both: (a) where the captures allow it, else (b). Recommendation: (a) for subtests plus real concurrency for top-level parallel tests, since it is the only option that keeps go test's order and stays memory-safe.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: scope recorded (d10812c).
- T2: test file selection (7a4afef); T3 blocked (decision needed: caller positions).
