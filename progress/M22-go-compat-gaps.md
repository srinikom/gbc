# Progress: M22-go-compat-gaps

## Current State  (rewritten each session)
- **Closed 2026-11-16** (planning session, close-out): plan moved to `plans/done/`, retrospective in the plan; all decisions marked "human to confirm" were confirmed.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): no `...mut T` syntax; the translator maps element-writing Go variadics to a `mutview[T]` parameter (0024 decision 6).
- 2026-11-16 (planning, human): `%T` prints GBC spelling for GBC-only types (0024 decision 2).
- 2026-11-16 (planning, human): `%#v` is in scope; nested boxes print as `&main.P{…}` (0024 decision 4).
- 2026-11-16 (planning, human): several plans may be active at once, ordered by priority (AGENTS.md session protocol step 1).
- 2026-11-16 (T1): generic callees infer type arguments from g's results (Go does; 0024 decision 1 now says so). Human to confirm in review.
- 2026-11-16 (T1): `defer fmt.Println(g())` owns g's results in the defer record until the call runs (other deferred fmt operands stay borrowed, 0022); they drop after printing, last first. Human to confirm in review.
- 2026-11-16 (T1): the translator keeps the parameters of `f` in `f(g())` owned (the results cannot be borrowed at the call site) and rejects the call when `f`'s variadic parameter becomes an owned `[]T`; documented in 0016, 0024 and limitations.

- 2026-11-16 (T2): beyond 0024's list, `%U`, `%#b`, integer precision, rune-counted widths, zero padding of every operand kind and byte slices as strings for `%s %q %x %X` follow Go (they share the ported code); `%T` accepts non-printable operands (`*func`) in constant formats only. Recorded in 0024 decision 3. Human to confirm in review.
- 2026-11-16 (T2): `GoName` (Go-style type spelling) is now recursive, so run-time panics and `%!d(T=…)` also print `[]main.P` and `main.Pair[int,main.P]`; prelude types drop the `__gbc_` prefix (`*errors.errorString`).

- 2026-11-16 (T3): under `%#v` references print the value they refer to (as `%v` does), an empty slice prints `[]int(nil)` (empty slices are nil in GBC), a box of a basic value prints `&5`, and the `errors.New` identity field is hidden (`&errors.errorString{s:"boom"}`). Recorded in 0024 decision 4 and limitations. Human to confirm in review.
- 2026-11-16 (close-out, human): every decision above marked "human to confirm" is confirmed.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (compacted at close-out, 2026-11-16)
- 7 sessions on 2026-11-16: one planning session (design and plan approved), one implementation session per task, close-out. Per-task details: the evidence in `plans/done/M22-go-compat-gaps.tasks.yaml` and the commits listed in the plan's retrospective.
