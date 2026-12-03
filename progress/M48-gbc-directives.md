# Progress: M48-gbc-directives

## Current State  (rewritten each session)
- T1 (directive parser, 161b9fc) done 2026-12-03. T2 in progress (validation: unknown names with did-you-mean, placement, missing parameters/fields, duplicates; wires Collect into Go-source compiles).

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decisions 3, 4 and 7.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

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
