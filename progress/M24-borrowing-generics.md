# Progress: M24-borrowing-generics

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 done (d5124c1). Instances of generic declarations keep their lifetime fields (`lifeOnly`), so they reuse 0008's borrowing-struct and lifetime machinery.
- **Next action:** T2 (borrow checking of generic borrowing code); T3 is also ready.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): lifetime parameters on generic declarations; type arguments stay owned; borrowed type arguments not planned (0026 decisions 1-2).
- 2026-11-16 (planning, human): constraints that refer to type parameters are in M24 (0026 decisions 5-6).
- 2026-11-16 (planning, human): generic function values (M28) and generic sort/slices library code (M29) split into their own queued plans.

- 2026-11-16 (T1): an instance keeps the lifetime fields of its declaration's parameter list; `Iter[int]` (TypeName) has `LifeParams`, and `Iter[T, a]` passes the trailing arguments as lifetime arguments. Generic functions take no explicit lifetime arguments (lifetimes are never inferred from or into type arguments).
- 2026-11-16 (T1): duplicate names across type and lifetime parameters report "T redeclared".

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed `gbc check` on a scratch program: generic interface `Lesser[T]` declares fine; `[T Lesser[T]]` and `[S ~[]E, E cmp.Ordered]` give "constraints that refer to type parameters are not supported"; `[T any, a lifetime]` gives "a declaration cannot have both type parameters and lifetime parameters".
- Wrote 0026, the plan and five tasks, and the M28/M29 drafts; approved.

### Session 1: 2026-11-16, implementation (T1)
- `typeParams` returns lifetimes declared after the type parameters; `instantiateFunc`/`instantiateType` keep them; `genericTypeInstance` splits lifetime arguments; `genericRecv` accepts `G[T, a]` receivers.
- New fail fixture `generics_lifetimes_types.go`; 0023 example and limitation updated. `make check` green.
