# Progress: M55-per-field-lifetimes

## Current State  (rewritten each session)
- T1 done: the borrow checker keeps one loan set per lifetime parameter of a borrowing struct with several (0049 decisions 1-6, 8). Next: T2 (translator directives).
- Left for the coordinator: full `make check` on merge.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): new design doc 0049 amending 0008 and 0025; loan sets by lifetime-parameter position, union where a position is unknown.
- 2026-12-05 (planning, delegated): no receiver bounds; inference from the receiver type and field types.
- 2026-12-05 (planning, delegated): elided positions of a mut[S] pointee are distinct (a callee cannot move data between them); positions sharing a lifetime are merged in the caller after the call.
- 2026-12-05 (planning, delegated): no gbcsyntax fixture has a struct with two lifetimes; T3 rescans after the directives land.
- 2026-12-05 (T1, delegated, soundness-preserving): new 0049 decision 8. Opaque calls (interface, method value) carry no signature to merge positions by, so a method whose receiver names one lifetime twice (mut[S[a, a]]) cannot satisfy an interface method or be a method value; a closure calling it on a captured variable is rejected in its body. Chosen as the restrictive option (the alternative, merging positions at the conversion, was not needed by any program).
- 2026-12-05 (T1): a store the checker cannot attribute to one position must be allowed in every position it may reach (intersection of the allowed origins).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote 0049, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, implementation (T1)
- Per-position loan sets in internal/borrow (slots.go); per-position return/store checks, flows and merges; type rule for mut[S[a, a]] receivers through interfaces and method values (found by an adversarial probe). GBC-syntax run, fail, types and adversarial fixtures; 0008, 0049, limitations, testing docs. Driver fixture tests, borrow, types and translate tests green.
