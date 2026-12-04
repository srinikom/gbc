# Progress: M49-modular-inference

## Current State  (rewritten each session)
- T1 drafted (0040 "Summary contents (M49 T1)"), status blocked: needs the human's review of the list and a decision on the proposed rules for upward facts. T2-T10 depend on it, so M49 waits; work moved to M50/M52. Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decision 1 (inference step) and open question 8.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- 2026-12-04 T1: decision needed. Eight facts flow upward today (an importer changes the imported package: interface parameter modes, function values, index-result writes, ref/mut result form, -rc repairs, exported globals, mutex grouping of exported fields, borrowing structs). Per-package summaries need a rule for each; 0040 proposes (1) unify interface modes only within the interface's package, (2) decide from the package alone, conservatively, with directives to override, (3) -rc in an importer becomes an error suggesting //gbc:shared. All weaken today's results (open question 1).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: inventory written into 0040; blocked on the human's review (acceptance) and the upward-fact rules.
