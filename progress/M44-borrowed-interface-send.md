# Progress: M44-borrowed-interface-send

## Current State  (rewritten each session)
- Planned and approved 2026-12-05 under the human's delegation: design 0051, tasks T1 (checker, fail fixtures) and T2 (run fixtures, docs).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): a borrowed interface is never Send or Sync (0051 decision 1); any value may be lent as one (decision 2); no per-borrow bit, no signature syntax or inference (decision 3); thread-safe borrowed-interface parameters are left to M58's directive.
- 2026-12-05 (planning, delegated): new design doc 0051 rather than an amendment to 0011/0005 (it supersedes a rule of 0011 and audits every crossing path); 0011 and 0005 point to it.
- 2026-12-05 (planning): compatibility measured with decision 1 applied: go test ./internal/types ./internal/borrow ./internal/translate ./stdlib/... ok; fail fixtures fail only on shared_types.go's two lending lines; gbc check over every fixture, bench and Go by Example program using wg.Go reports nothing new.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Proposals for a planning session
- M58 (thread-safe function types): let the same thread-safety directive mark a borrowed-interface parameter (Go: a parameter of interface type) thread-safe, as Rust's `&(dyn Tr + Sync)`: the body may then capture it in `wg.Go`, and lending checks Sync (ref) / Send (mut) at the call. Also consider inferring it for Go functions whose interface parameter reaches `wg.Go` (as M58 already plans for func parameters). Until then such Go code is rejected (0051 compatibility impact).

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Reproduced the mut[I] -> ref[I] race under ThreadSanitizer (gbc build -tsan, cell holder lent as mut[getter], converted to ref[getter], used by wg.Go and the spawner).
- Found that method values bound through a borrowed interface escape the wg.Go walk (the receiver place has the interface type); fix planned in T1.
- Wrote 0051, the plan and tasks; moved the plan to plans/active/.
