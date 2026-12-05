# Progress: M55-per-field-lifetimes

## Current State  (rewritten each session)
- Planned and approved under the human's delegation (2026-12-05): design 0049, tasks T1-T3. Next: T1 (checker).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): new design doc 0049 amending 0008 and 0025; loan sets by lifetime-parameter position, union where a position is unknown.
- 2026-12-05 (planning, delegated): no receiver bounds; inference from the receiver type and field types.
- 2026-12-05 (planning, delegated): elided positions of a mut[S] pointee are distinct (a callee cannot move data between them); positions sharing a lifetime are merged in the caller after the call.
- 2026-12-05 (planning, delegated): no gbcsyntax fixture has a struct with two lifetimes; T3 rescans after the directives land.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote 0049, the plan and tasks; moved the plan to plans/active/.
