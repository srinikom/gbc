# Progress: M54-program-header-split

## Current State  (rewritten each session)
- Planned and approved 2026-12-05 under the human's delegation; tasks T1-T4 todo.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): program declarations go inline into each unit that names them (name closure in program order), not into package or per-instance headers; a unit includes the headers of other packages only for names it uses; unused instance helpers are dropped by a name reachability pass; a -Werror=implicit-function-declaration syntax test guards against missing prototypes hidden by -w. Recorded in 0041 "Amendment (2026-12-05, delegated)" at T2.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Open questions decided (plan "Decided"); tasks written. First baseline run of the module part of bench/buildtime.sh (load average 4-8 from other agents): c2ed868 cold 6.04 s, warm 4.69, body 5.79, API 5.39; 7a2a33f cold 7.00, warm 1.06, body 1.63, API 7.24.
