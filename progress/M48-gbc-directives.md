# Progress: M48-gbc-directives

## Current State  (rewritten each session)
- Done 2026-12-03: T1, T2, T5, T6 (8e66eb5), T7 (9fcacc3), T8 (82e5877), T12 (67f9108), T16 (0f286d5). T9 in progress (//gbc:shared sync). T3 and T4 wait for the directives they concern (Decisions).
- T12 and T16 were implemented by parallel agents in worktrees at the human's request ("if others can be run in parallel go for it") and cherry-picked; marking several tasks in_progress then failed roadmap-check (at most one per plan), so further tasks run one at a time (human, review 2026-12-03).

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decisions 3, 4 and 7.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

- 2026-12-03 (implementation): T3 (stale directives; its description says "Needs first: any directive") and T4 (suggest the directive in each diagnostic it resolves) are done after the directives they concern exist (T5-T16), not in ID order: a stale check needs a directive that has an effect, and suggesting a directive that does nothing yet would mislead.
- 2026-12-03 (T8): pointer-receiver methods of rc types get inferred ref/mut receivers and are called through Borrow()/BorrowMut(); this also fixes them under -rc (previously rejected as "invalid receiver type rc[cell[T]]").
- 2026-12-03 (T12): same-package inference of interface method mutability kept (equivalent to an implicit mark in the interface's package); cross-package needs //gbc:mut. translate/mod/ifacemut gained the directive.
- 2026-12-03 (T16): reachability roots are main, init and package initializers (library builds: the root package's exported API); converting a value with an unsupported method to any interface counts as reaching it.
- 2026-12-03 (review, human): tasks of one plan run one at a time (parallel proposal declined); T12's rule accepted as implemented (same-package inference kept, cross-package needs //gbc:mut); T3/T4 stay after the directive tasks; translator warnings missing from Go-input builds to be fixed as maintenance.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none; the 2026-12-03 proposal to allow parallel tasks within a plan was declined by the human the same day)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.
- 2026-12-03 T1: internal/directive.Collect (161b9fc); not yet called by the build.
- 2026-12-03 T2: validation (c3d1735); first make check failed in TestCorpus (it saw directives_bad.go's intended errors), fixed by exempting directives_bad*.go.
- 2026-12-03 T5: mode pins (8547086); a contradicted pin is reported by GBC's checker at the Go line (no new message); pins on Copy types, wrong slice/non-slice modes and function values are directive errors.
- 2026-12-03 T6 (8e66eb5), T7 (9fcacc3), T8 (82e5877), T12 (67f9108, agent), T16 (0f286d5, agent): make check green on 0f286d5. First attempt failed roadmap-check (three tasks in_progress).
