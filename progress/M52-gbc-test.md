# Progress: M52-gbc-test

## Current State  (rewritten each session)
- All tasks T1-T13 done (2026-12-04); make check green at 934c1f2 (covers every code change), sanitize and tsan runs recorded per task.
- Next: close-out in a planning session (retrospective; lessons to tests/AGENTS.md; limitations/performance/testing docs; move the plan to plans/done/). Open item for it: gbc test cannot resolve a module required only by tests (go list -deps without -test; 6 corpus packages) — decision needed if pursued. The testing packages stay GBC (M53 T5); revisit converting them to Go at close-out.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 (review Q9).
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.
- 2026-12-04 (human, answering T3's decision needed): caller positions come from a compiler-supplied call site (like Rust's #[track_caller]): the testing reporting methods, and functions that call t.Helper(), receive a hidden call-site argument. T3 unblocked.
- 2026-12-04 (T3, implementer): call sites as decided: //gbc:callsite (stdlib functions and interface methods) adds a hidden ref[string] "file.go:line" parameter; //gbc:helper (t.Helper) makes the calling declared function pass its own call site on. A call-site function used as a value, or through an interface that does not mark the method, gets its declaration's position (0040 "The testing package and call sites").
- 2026-12-04 (T3, implementer): FailNow/SkipNow unwind by panicking with a sentinel the runner recovers; a test's own recover() therefore also stops them (Go's Goexit cannot be recovered). t.Cleanup takes an owning closure, so it cannot capture t. Recorded in limitations.
- 2026-12-04 (T4, implementer): the test build mirrors the module with symbolic links and marks the package directory (gofiles.TestMarker) so every loader includes its _test.go files; the runner is a generated main package with a Go twin (calls each test from a literal, so *testing.T is inferred mut) and a GBC twin. No overlay plumbing through translator, frontend and driver.
- 2026-12-04 (T4, implementer): -run patterns with / (subtests) are rejected with an error: matching subtest names needs regular expressions at run time, and GBC's standard library has no regexp package. Top-level names are matched with Go's regexp when the runner is generated. See Plan change requests.
- 2026-12-04 (human, answering T6's decision needed): option (a): a t.Run literal that calls t.Parallel() becomes an owning, Send *func(mut[T]) closure with its captures moved or cloned in; top-level parallel tests run concurrently.
- 2026-12-04 (human, answering T8's decision needed): option (a): the translator adapts a literal passed to f.Fuzz (GBC's F.Fuzz(ff func(mut[T], ref[[]any])), the adapter clones each argument out); gbc test parses corpus files.
- 2026-12-04 (human): plan change requests approved and recorded in the plan's table: -run subtest patterns wait for regexp (M41); new task T13 (boxed clones for testing's reporting arguments).
- 2026-12-04 (T13, implementer): reporting arguments are formatted at the call site (t.Log(xs) -> t.Logf(&"%s", fmt.Sprintln(xs))) instead of boxing a clone as the plan change said: GBC's fmt prints a box as a pointer (&[1 2]), so a boxed clone would not print what Go prints; fmt borrows, so nothing is copied either.
- 2026-12-04 (T8, implementer): F.Fuzz takes Go's names of the argument types after the adapter (`Fuzz(ff func(mut[T], ref[[]any]), types ...string)`), which the translator supplies, so seeds are type-checked before any runs with Go's messages; the f inside the fuzz function is rejected entirely (GBC cannot lend f while Fuzz holds it), where Go panics only for some methods.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (2026-12-04: both below approved by the human and recorded in the plan's "Plan changes" table.)
- 2026-12-04 (T4): T1's scope lists `-run REGEXP (with / for subtests)` under T4. Subtest matching needs a regexp package in GBC's standard library (none exists); proposal: move subtest patterns to a task after a regexp package (or implement a regexp package as its own task). Until then gbc test rejects `/` in -run with a clear error.
- 2026-12-04 (T10): found that a slice, map or struct passed to testing's reporting methods (`t.Errorf("got %v", xs)`, very common in Go tests) is not translated: the std `...any` parameter is not boxed, and boxing by move (as for a user `...any` function) would make later uses of `xs` errors. Proposal: a task (M52) where the translator passes a boxed clone to formatting-only `...any` parameters of the standard library (testing's Log/Error/Fatal/Skip families); a clone is not observable since formatting only reads. Until then it is listed in limitations.

## Blockers
- (none; T6 and T8 decided by the human 2026-12-04, see Decisions. Their earlier analysis is in git history.)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: scope recorded (d10812c).
- T2: test file selection (7a4afef); T3 blocked (decision needed: caller positions).

### Session: 2026-12-04, implementation (evidence)
- Per-task make check: T3 (7099e54) green, T5 (87716ed) green, T7/T10 green at 2db6818, T9 green at c55c4ba. T4 (ac6540d) was green except for one run of TestRunFixtures/time_timer_deadlock/threads under double load. That fixture needs main to print within 10ms of a channel send; rerun alone it passed 3/3. It is a timing flake in the fixture.
- T9 was done by a worktree agent (883b4c7) and cherry-picked as c55c4ba. The agent found a codegen issue it worked around in iotest: mutex[T] of an unexported struct T lands in the public C header while T lands in the private one ("field 'v' has incomplete type"). Not fixed; candidate maintenance fix.

### Session: 2026-12-04, implementation (T8, T11, T13)
- T11 (worktree agent; ecfe9dd + fixes 9042cd7, f38b81a): TestGoTestParity over the Go-source fixtures (14/16 packages equal, 2 listed differences), ecosystem manifest tests column (no corpus package's tests comparable yet: 40 blocked, 15 none, 2 go-build-failed). Open: gbc test cannot use a module required only by tests (dependency graph from go list -deps without -test); fixing changes resolution for every build: decision needed if pursued.
- T13 (728bf81): reporting arguments formatted at the call site (see Decisions).
- T8 (worktree agent; 7f1b890 + fix 932bda3): fuzz targets as seed tests; TestGbcTestFuzz equal to go test plain, -v and -run; discover's fuzz target removed from the parity test's known differences.
- T6 (worktree agent; ddb8ae6 + fix 6dffde5): parallel tests, RunOwned with an owning Send closure; tsan ok. T12 (fa12cc5): README Tests section, 0040 notes completed (T9 added, T13 moved). Milestone implementation complete.
