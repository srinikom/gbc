# Progress: M47-go-source-front-end

## Current State  (rewritten each session)
- T1 done (aa0b6ae): DetectLang. T2 done (a9ffced): build constraints with the gbc tag. T3 done (09894c3): Result.Lowered with a byte-exact Go position map. T4 done (d632d4b): gbc compiles Go input through internal/gosrc and an overlay. T5 done (3c5e418): mixed packages. T6 done (270349f): diagnostics at Go positions. T7 done (a86353a): sources untouched. T8 done (9eb04e5): #line + -g for Go input. T9 done (24414e2): TestGoStillBuilds. T10 done (2bda7e4): all translate inputs run as Go. T11 done (c3e998f): Go by Example as Go source. T12 done (779702a): lowering cache. T13 done (09d7308): docs. T14 in progress (-explain). Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved with 0040 decisions 1, 2 and 5; Go is the input language, GBC syntax retired for users (M53); gocompat fixtures stay on the GBC path until M53; errors show the GBC form only with -explain (T14 added).
- 2026-12-02 T4: CLI -clone/-rc accepted for Go input until M48 directives (needed for translate fixtures with // flags:); error[translate] is a new diagnostic category.
- 2026-12-02 T1: detection is syntactic (no go/types); Go-detected packages whose Go type check fails fall back to GBC until M53; -lang=go|gbc|auto overrides, the harness uses gbc for existing fixtures.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

- 2026-12-02 (human): gbc/!gbc twins whose modes differ are reported once at the Go declaration with both signatures ("the gbc twin F:L declares X, but this function lowers to Y"); the translator does not read GBC signatures for call sites. Implemented in internal/translate/twins.go.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- 2026-12-02 (not blocking; pre-existing, M39): TestRunFixtures/time_timers/threads failed once under make check with "leak detected: 6056 allocations, 6053 frees"; 0 failures in 35 reruns (20 under full CPU load). Likely an exit-time race with the pending AfterFunc (time_timers.go:92) in the threads runtime. Human (2026-12-02): log and move on; fix as maintenance on main when it reproduces or M39 code is next touched.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned the Go source mode track (0040, 0041; M47-M53); two reviews with the human; M47 approved and activated.

### Session: 2026-12-02, implementation (agent)
- Baseline make check green. T1: syntactic language detection with fixtures (aa0b6ae). Scan of existing fixtures: 47/148 run and 21/98 fail fixtures are Go syntax, so the harness must force -lang=gbc (T4).
- T2: gofiles.List with the gbc tag for gbc, without for the translator (a9ffced). Found: translating a package with gbc/!gbc twins fails (the lowered !gbc twin keeps its constraint and GBC excludes it); it failed before T2 too (duplicate declarations). T5 handles it.
- T3: Result.Lowered + GoOffset/GoPosition (09894c3).
- T4: gosrc + overlay; translator check moved onto the overlay (no temp dir); in-memory sources checked under a nonexistent root so the repo's go.mod does not apply; bench scripts pinned to -lang=gbc (d632d4b). The constraints module now translates and runs through the Go path (most of T5).
- T5: testdata/gosrc/mixed; gbc-file diagnostics keep their position; mode mismatch between twins rejected, decision needed on reading GBC twin signatures (Decisions) (3c5e418). Lesson: scratch Go files under tmp/ break go build ./... (make check failed once); keep scratch in the scratchpad.
- T6: gosrc.toGoPositions; TestGoSourceDiagPositions over translate/fail + gosrc/fail (270349f).
- T7: TestGoSourceUnchanged (a86353a).
- Review (human): twin mismatch → report it (done, 85f4c62); timer flake → log and move on.
- T8: #line per statement, held across multi-line C (one #line numbers only the next line: a first version drifted to lines past the end of the file), reset after functions; -g for Go input (9eb04e5). Note: under this shell's PATH, cc from linuxbrew fails to link -fsanitize builds (glibc symbol mismatch); use PATH=/usr/bin:/bin as make does.
- T9: TestGoStillBuilds over testdata/gosrc + translate inputs (24414e2).
- T10: TestTranslateInputsAsGo, 47/47 match go run, none needed listing (2bda7e4).
- T11: TestGoByExample in internal/gosrc on the Go path (c3e998f). make gobyexample was already red before this task: five rejected:M40 entries compile since M40 T5/T6 (manifest not updated there); left for M40 (statuses must stay unchanged here).
- T12: lowering cache keyed by exe hash + flags + roots, validated by input SHA-256s and directory listings; -fdebug-prefix-map makes -g builds reproducible (779702a).
- T13: README quick start, gbc_vs_go, limitations (09d7308).
