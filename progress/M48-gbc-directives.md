# Progress: M48-gbc-directives

## Current State  (rewritten each session)
- T1 (161b9fc), T2 (c3d1735), T5 (8547086) done 2026-12-03. T6 in progress. T3 and T4 are ready by deps but wait for implemented directives (see Decisions).

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decisions 3, 4 and 7.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

- 2026-12-03 (implementation): T3 (stale directives; its description says "Needs first: any directive") and T4 (suggest the directive in each diagnostic it resolves) are done after the directives they concern exist (T5-T16), not in ID order: a stale check needs a directive that has an effect, and suggesting a directive that does nothing yet would mislead.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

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
