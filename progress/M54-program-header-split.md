# Progress: M54-program-header-split

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): quiet-machine re-run recorded in docs/performance.md (cold +12% vs c2ed868 at M54, gap recorded); plan in plans/done/ with a retrospective.

- T1-T4 done (T1 bfece3b, T2 756b026, T3 8b63487, T4 this commit). Goal met for includes and incremental API builds (TestUnitIncludes, TestIncrementalAPI checks c.c). Cold-build parity with c2ed868 NOT shown: compiler CPU within 4%, total CPU +9% (M51: +22%), wall time unmeasurable at load 13-50; recorded with a follow-up request below. Left for the coordinator: full make check; close-out.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): program declarations go inline into each unit that names them (name closure in program order), not into package or per-instance headers; a unit includes the headers of other packages only for names it uses; unused instance helpers are dropped by a name reachability pass; a -Werror=implicit-function-declaration syntax test guards against missing prototypes hidden by -w. Recorded in 0041 "Amendment (2026-12-05, delegated)" at T2.
- 2026-12-05 (T2): measured but not done: a precompiled gbc_rt.h (gcc .gch) cuts a unit's fixed cost from 0.05-0.06 to 0.01-0.02 s CPU and gives identical objects without -g, but different debug info with -g, needs a ninja rule and has no clang equivalent; left out (0041 amendment).
- 2026-12-05 (T2): the cold-build comparison uses compile CPU (CC wrapper) and total CPU besides wall time: the machine is shared (load 4-46) and wall medians swing by 2x.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-05 (T4, follow-up, not blocking): profile gbc's own CPU in a cold module build (about 3 s more than at c2ed868: front end +0.4-0.75 s, the rest tree writing, transitive cache keys, build files) and repeat bench/buildtime.sh on a quiet machine to settle the wall-clock acceptance item; separately, translate.(*Lowered).GoPosition is linear per lookup (15 of 22 s generating the 3,002-instance program). Suggested as a new queued plan or a task at close-out.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Open questions decided (plan "Decided"); tasks written. First baseline run of the module part of bench/buildtime.sh (load average 4-8 from other agents): c2ed868 cold 6.04 s, warm 4.69, body 5.79, API 5.39; 7a2a33f cold 7.00, warm 1.06, body 1.63, API 7.24.

### Session: 2026-12-05, implementation (delegated)
- T1: baselines committed (bfece3b): module part of bench/buildtime.sh, c2ed868 vs 7a2a33f.
- T2: no program header. First run of the module fixtures failed on spawn records (heapClosure wrote g.envs directly, not the per-unit list); the -fsyntax-only test with -Werror=implicit-function-declaration exists because -w would hide a missing prototype. Compile CPU of the module's units back to c2ed868's (33.6 vs 33.2 s; M51 37.4 s). Found, not fixed (outside M54): translate.(*Lowered).GoPosition scans linearly (lineCol/offsetOf), 15 of 22 s of compiling the 3,002-instance program; translator planRange/usedName ~2 s of the module's 4 s front end.
- T3: unused helpers dropped by a name reachability pass (placeHelpers): 5 on the module, 3,000 on the instance program (map mins/mdel/mmut); no unused helper of a named type. Sanitize ok.
- T4: measured c2ed868 / M51 / M54 interleaved (CPU-based, load 13-50): module total CPU 33.8 / 41.1 / 37.0 s, compiler CPU 30.6 / 35.3 / 31.7 s; instance program compiler CPU 163.7 / 180.2 / 162.7 s. Full bench/buildtime.sh run too noisy to use. Docs: performance.md, 0041 amendment, limitations, testing.
- 2026-12-05 — quiet-machine build-time re-run (4 binaries, medians of 5) recorded; close-out (coordinator).
