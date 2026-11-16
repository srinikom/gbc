# Progress: M24-borrowing-generics

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: all five tasks done (T1 d5124c1, T2 3b59990, T3 911d52e, T4 b08aa8e, T5 8471f8f); maintenance fix 00afdbd.
- **Next action:** close-out in a planning session. Open: the intermittent LeakSanitizer report in `conc_*/user` under the full `make sanitize` run (see Blockers).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): lifetime parameters on generic declarations; type arguments stay owned; borrowed type arguments not planned (0026 decisions 1-2).
- 2026-11-16 (planning, human): constraints that refer to type parameters are in M24 (0026 decisions 5-6).
- 2026-11-16 (planning, human): generic function values (M28) and generic sort/slices library code (M29) split into their own queued plans.

- 2026-11-16 (T1): an instance keeps the lifetime fields of its declaration's parameter list; `Iter[int]` (TypeName) has `LifeParams`, and `Iter[T, a]` passes the trailing arguments as lifetime arguments. Generic functions take no explicit lifetime arguments (lifetimes are never inferred from or into type arguments).
- 2026-11-16 (T1): duplicate names across type and lifetime parameters report "T redeclared".

- 2026-11-16 (T2): no borrow-checker change was needed: archetype and concrete instances keep their lifetime parameters (T1), the archetype instance is borrow checked with parameter origins, and errors at a generic definition are reported once: `gbc check fail/generics_borrow.go` prints the `Reset` and `Pick` errors once each although both generics have two instances.

- 2026-11-16 (T3, human to confirm): T3's run fixture is split. `run/generics_constraints.go` (gocompat) uses Go-compatible bodies; the 0026 forms that GBC's ownership makes non-Go (`Max[S ~[]E, E cmp.Ordered](s ref[S]) E` cloning a string result, `Min[T Lesser[T]]` with `ref` parameters) are in `run/generics_constraints_gbc.go`, checked against a hand-written Go twin.
- 2026-11-16 (T3): a dependent constraint is resolved per type-argument list in a scope binding the declaration's parameters (`depBound`); satisfaction errors say "the constraint is not valid for these type arguments" when that resolution fails. Archetypes of dependent parameters are placeholders filled after all are created; a single `~X` term (or a type literal) gives the archetype underlying `X`.

- 2026-11-16 (T4): the fixture's iterator returns `&it.s[0], false` at the end (bench/go/tokenize.go's shape); a `nil` result there is a nil-able pointer, which 0025 does not translate.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (not M24's) `make sanitize` intermittently reports a 96-byte leak in `conc_abort/user` and `conc_goroutine_panic/user` when the whole suite runs in parallel; each passes 6/6 alone. Pre-existing (seen during M22). Candidate maintenance item: find the allocation (C main, user scheduler) that is unreachable only under load.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed `gbc check` on a scratch program: generic interface `Lesser[T]` declares fine; `[T Lesser[T]]` and `[S ~[]E, E cmp.Ordered]` give "constraints that refer to type parameters are not supported"; `[T any, a lifetime]` gives "a declaration cannot have both type parameters and lifetime parameters".
- Wrote 0026, the plan and five tasks, and the M28/M29 drafts; approved.

### Session 1: 2026-11-16, implementation (T1)
- `typeParams` returns lifetimes declared after the type parameters; `instantiateFunc`/`instantiateType` keep them; `genericTypeInstance` splits lifetime arguments; `genericRecv` accepts `G[T, a]` receivers.
- New fail fixture `generics_lifetimes_types.go`; 0023 example and limitation updated. `make check` green.

### Session 2: 2026-11-16, implementation (T2)
- Fixtures `run/generics_borrow.go`, `fail/generics_borrow.go`, `fail/generics_borrow_types.go`; instance spelling `Iter[T, a]`.
- While writing the storage cases found that `&S{...}` of a (plain or generic) borrowing struct was accepted and could use freed memory; fixed as maintenance 00afdbd.
- `make check` green.

### Session 3: 2026-11-16, implementation (T3)
- `resolveBounds` marks dependent constraints; `depBound`/`boundFor` substitute; `fillDepArchetypes`; `coreInfer` (Go's core-type inference).
- Fixtures `run/generics_constraints.go` (gocompat), `run/generics_constraints_gbc.go`, `fail/generics_constraints.go`. `make check` green.

### Session 4: 2026-11-16, implementation (T4)
- Translator: generic structs no longer rejected; `, a lifetime` appended to the type-parameter list; instance spelling `Iter[T, a]` in receivers.
- Fixture `testdata/translate/generic_iter.go`; fail case removed. `make check` green.

### Session 5: 2026-11-16, implementation (T5)
- Performance compared with the M23 compiler: no regression (docs/performance.md). Docs updated; `make fuzz FUZZTIME=120s` clean; `make sanitize` new fixtures clean, two known flaky conc leaks (Blockers).
