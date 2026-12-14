# Progress: M24-borrowing-generics

## Current State  (rewritten each session)
- **Closed 2026-11-16** (planning session, close-out): plan moved to `plans/done/`, retrospective in the plan; all decisions marked "human to confirm" were confirmed.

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
- 2026-11-16 (close-out, human): every decision above marked "human to confirm" is confirmed.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (resolved) the intermittent 96-byte LeakSanitizer report in `conc_abort/user` and `conc_goroutine_panic/user` under the full `make sanitize` run: fixed in M25 T1 (d4bd349), the main goroutine's stack was not yet an LSan root when another thread ended the program mid-switch.

## Log  (compacted at close-out, 2026-11-16)
- 6 sessions on 2026-11-16: one planning session (design and plan approved), one implementation session per task, close-out. Per-task details: the evidence in `plans/done/M24-borrowing-generics.tasks.yaml` and the commits listed in the plan's retrospective.
