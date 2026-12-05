# Progress: M54-program-header-split

## Current State  (rewritten each session)
- T1-T3 done (baselines, no program header, unused helpers dropped); T4 (measurements against c2ed868 and 7a2a33f, docs) next.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): program declarations go inline into each unit that names them (name closure in program order), not into package or per-instance headers; a unit includes the headers of other packages only for names it uses; unused instance helpers are dropped by a name reachability pass; a -Werror=implicit-function-declaration syntax test guards against missing prototypes hidden by -w. Recorded in 0041 "Amendment (2026-12-05, delegated)" at T2.
- 2026-12-05 (T2): measured but not done: a precompiled gbc_rt.h (gcc .gch) cuts a unit's fixed cost from 0.05-0.06 to 0.01-0.02 s CPU and gives identical objects without -g, but different debug info with -g, needs a ninja rule and has no clang equivalent; left out (0041 amendment).
- 2026-12-05 (T2): the cold-build comparison uses compile CPU (CC wrapper) and total CPU besides wall time: the machine is shared (load 4-46) and wall medians swing by 2x.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Open questions decided (plan "Decided"); tasks written. First baseline run of the module part of bench/buildtime.sh (load average 4-8 from other agents): c2ed868 cold 6.04 s, warm 4.69, body 5.79, API 5.39; 7a2a33f cold 7.00, warm 1.06, body 1.63, API 7.24.

### Session: 2026-12-05, implementation (delegated)
- T1: baselines committed (bfece3b): module part of bench/buildtime.sh, c2ed868 vs 7a2a33f.
- T2: no program header. First run of the module fixtures failed on spawn records (heapClosure wrote g.envs directly, not the per-unit list); the -fsyntax-only test with -Werror=implicit-function-declaration exists because -w would hide a missing prototype. Compile CPU of the module's units back to c2ed868's (33.6 vs 33.2 s; M51 37.4 s). Found, not fixed (outside M54): translate.(*Lowered).GoPosition scans linearly (lineCol/offsetOf), 15 of 22 s of compiling the 3,002-instance program; translator planRange/usedName ~2 s of the module's 4 s front end.
- T3: unused helpers dropped by a name reachability pass (placeHelpers): 5 on the module, 3,000 on the instance program (map mins/mdel/mmut); no unused helper of a named type. Sanitize ok.
