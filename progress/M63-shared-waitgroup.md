# Progress: M63-shared-waitgroup

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0060 accepted (delegated). Next: T1.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): a new type sync.CountingWaitGroup rather than a position-dependent second mode of sync.WaitGroup (0060 decision 1).
- 2026-12-05 (planning, delegated): structs holding a WaitGroup are shared through arc[T] without a lock, inferred from the type declaration (0060 decision 5); //gbc:shared sync on such a type is a directive error (Wait under the lock would deadlock).
- 2026-12-05 (planning, delegated): go p.M(args) on an arc-shared handle becomes go func() { p.M(args) }() only when the arguments are constants, variables or field selections (0060 decision 6).
- 2026-12-05 (planning, delegated): Go's WaitGroup misuse panics are not reproduced (class 1 difference, 0060 decision 2).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read 0010, 0016, 0043 decision 7, 0046, the runtime WaitGroup and the translator's rc machinery; design 0060 written; plan approved under delegation and moved to plans/active; tasks T1-T3 written.
