# Progress: M47-go-source-front-end

## Current State  (rewritten each session)
- **Closed 2026-12-03** (planning session, close-out at the human's request): T1-T14 done (T1 b3c73d8 ... T14 2313813); retrospective in the plan; plan and tasks in `plans/done/`. Carried: time_timers flake (maintenance), stale rejected:M40 Go by Example entries (M40).

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved with 0040 decisions 1, 2 and 5; Go is the input language, GBC syntax retired for users (M53); gocompat fixtures stay on the GBC path until M53; errors show the GBC form only with -explain (T14 added).
- 2026-12-02 T4: CLI -clone/-rc accepted for Go input until M48 directives (needed for translate fixtures with // flags:); error[translate] is a new diagnostic category.
- 2026-12-02 T1: detection is syntactic (no go/types); Go-detected packages whose Go type check fails fall back to GBC until M53; -lang=go|gbc|auto overrides, the harness uses gbc for existing fixtures.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

- 2026-12-02 (human): gbc/!gbc twins whose modes differ are reported once at the Go declaration with both signatures ("the gbc twin F:L declares X, but this function lowers to Y"); the translator does not read GBC signatures for call sites. Implemented in internal/translate/twins.go.
- 2026-12-03 (close-out, human): closed; no open plan change requests.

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
- Baseline make check green. T1: syntactic language detection with fixtures (b3c73d8). Scan of existing fixtures: 47/148 run and 21/98 fail fixtures are Go syntax, so the harness must force -lang=gbc (T4).
- T2: gofiles.List with the gbc tag for gbc, without for the translator (fe0c190). Found: translating a package with gbc/!gbc twins fails (the lowered !gbc twin keeps its constraint and GBC excludes it); it failed before T2 too (duplicate declarations). T5 handles it.
- T3: Result.Lowered + GoOffset/GoPosition (6589cef).
- T4: gosrc + overlay; translator check moved onto the overlay (no temp dir); in-memory sources checked under a nonexistent root so the repo's go.mod does not apply; bench scripts pinned to -lang=gbc (ccec4f3). The constraints module now translates and runs through the Go path (most of T5).
- T5: testdata/gosrc/mixed; gbc-file diagnostics keep their position; mode mismatch between twins rejected, decision needed on reading GBC twin signatures (Decisions) (099ca28). Lesson: scratch Go files under tmp/ break go build ./... (make check failed once); keep scratch in the scratchpad.
- T6: gosrc.toGoPositions; TestGoSourceDiagPositions over translate/fail + gosrc/fail (c0d23e9).
- T7: TestGoSourceUnchanged (9a95335).
- Review (human): twin mismatch → report it (done, ae8987a); timer flake → log and move on.
- T8: #line per statement, held across multi-line C (one #line numbers only the next line: a first version drifted to lines past the end of the file), reset after functions; -g for Go input (53cb476). Note: under this shell's PATH, cc from linuxbrew fails to link -fsanitize builds (glibc symbol mismatch); use PATH=/usr/bin:/bin as make does.
- T9: TestGoStillBuilds over testdata/gosrc + translate inputs (22591df).
- T10: TestTranslateInputsAsGo, 47/47 match go run, none needed listing (64bc9ae).
- T11: TestGoByExample in internal/gosrc on the Go path (83ab138). make gobyexample was already red before this task: five rejected:M40 entries compile since M40 T5/T6 (manifest not updated there); left for M40 (statuses must stay unchanged here).
- T12: lowering cache keyed by exe hash + flags + roots, validated by input SHA-256s and directory listings; -fdebug-prefix-map makes -g builds reproducible (fd00850).
- T13: README quick start, gbc_vs_go, limitations (9f9d37a).
- T14: -explain notes (in GBC / inferred) via Lowered.Explain (2313813). M47 implementation complete.
