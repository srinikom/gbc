# Progress: M22-go-compat-gaps

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation session 2: T1 done (`a3d15c4`).
- **Done:** T1 (multi-value call arguments).
- **Next action:** T2 (`%T`, `*`, space and `#` flags); T4 and T5 are also ready.
- **Note for T2/T3:** deferred `fmt` calls build their `Fmt` from defer slots in `deferCall` (internal/ir/lower.go), separately from `fmtArgs`; new operand kinds must be handled in both.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): no `...mut T` syntax; the translator maps element-writing Go variadics to a `mutview[T]` parameter (0024 decision 6).
- 2026-11-16 (planning, human): `%T` prints GBC spelling for GBC-only types (0024 decision 2).
- 2026-11-16 (planning, human): `%#v` is in scope; nested boxes print as `&main.P{…}` (0024 decision 4).
- 2026-11-16 (planning, human): several plans may be active at once, ordered by priority (AGENTS.md session protocol step 1).
- 2026-11-16 (T1): generic callees infer type arguments from g's results (Go does; 0024 decision 1 now says so). Human to confirm in review.
- 2026-11-16 (T1): `defer fmt.Println(g())` owns g's results in the defer record until the call runs (other deferred fmt operands stay borrowed, 0022); they drop after printing, last first. Human to confirm in review.
- 2026-11-16 (T1): the translator keeps the parameters of `f` in `f(g())` owned (the results cannot be borrowed at the call site) and rejects the call when `f`'s variadic parameter becomes an owned `[]T`; documented in 0016, 0024 and limitations.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed the four gaps against `gbc run`, `gbc translate` and `go run` (scratch programs): all rejected as 0024's motivation table shows; the translator rejects `fmt.Println(pair())` and turns an element-writing variadic into an owned `[]T`, so `scale(2, s...)` moves `s`.
- Wrote 0024, revised the plan and tasks (the `...mut T` proposal tasks replaced by T5, %#v split into T3); approved.

### Session 2: 2026-11-16, implementation (T1)
- `make check` green at `b40aceb` before starting.
- Found while reading the defer lowering: `defer fmt.Printf(f, …)` with a run-time format crashed the compiler; fixed separately as maintenance (`1f33b1b`, `b40aceb`, progress/maintenance.md).
- T1: the checker records synthetic operands for g's results (`types.Info.MultiArgs`, `Info.CallArgs`); the IR (`builder.operands`) moves them into statement temporaries. Inference, `go`, `defer` and fmt use the same operand list.
- Fixtures: run/multi_value_args (gocompat), run/multi_value_args_drop, fail/multi_value_args, fail/multi_value_args_move, translate/multivalue plus one CANNOT. `make check` and `make sanitize` green; committed `a3d15c4`.
