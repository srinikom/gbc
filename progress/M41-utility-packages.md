# Progress: M41-utility-packages

## Current State  (rewritten each session)
- Reactivated 2026-12-05 under the human's delegation: 0037 amended, plan in `plans/active/`, tasks T1-T12 rewritten. Next: T1 (bytes).

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-12-05 (planning, delegated by the human): packages written in Go under stdlib/gosrc and lowered by stdlib/lower; 0037 decisions 1-2 superseded (amendment).
- 2026-12-05 (planning, delegated): flag values are Ptr[T] handles over arc[mutex[T]] shared by the set and the program; the translator lowers *p and XxxVar(&v, ...) and reports other uses (sound: no borrow of the value is handed out).
- 2026-12-05 (planning, delegated): maps dropped (done in M38); task order follows the corpus (bytes, math/bits, base64/hex, regexp, sha256, rand, missing functions, flag, log, slog, fmt verbs, flips).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-12-05, planning (delegated)
- 0037 amendment, plan moved to active, tasks rewritten for the stdlib/gosrc pipeline.
