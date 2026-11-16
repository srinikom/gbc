# Progress: M27-error-wrapping

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: all tasks done: T1 (298aa49), T2 (ed8308c), T3 (cccf488), T4 (6614ac1), T5 (12dcca6).
- **Next action:** planning session: close-out of M27 (retrospective, move to plans/done/), and the open plan change request (T2 acceptance wording).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): `errors.As[T](&err)` returns `(ref[T], bool)` like a borrowing comma-ok assertion; the translator rewrites Go's `errors.As(err, &target)` (0028 decisions 5-6).
- 2026-11-16 (planning, human): one `%w` per `Errorf`; multiple `%w` and `errors.Join` rejected (0028 decision 1).
- 2026-11-16 (planning): "nothing wrapped" is a reference to a nil error (a nil field or the runtime's static nil error), mirroring the static zero value of failed comma-ok assertions (0005).

- 2026-11-16 (T1): `%w` errors are a separate prelude type `__gbc_wrapError` (printed as Go's `*fmt.wrapError`), not errorString with an extra field: `%#v` of `errors.New` values must stay `&errors.errorString{s:"..."}`. Both types carry an identity (first field) and `gbc_err_eq` compares it for either.
- 2026-11-16 (T1): with a non-constant format `%w` prints like `%v` and nothing is wrapped (the operand is only borrowed); documented in docs/limitations.md.
- 2026-11-16 (T1): a package-level error may wrap only `errors.New`/`fmt.Errorf` values or package-level errors, so sentinel copies (`__gbc_errorCopy`) can copy the whole chain and goroutines may share it.

- 2026-11-16 (T2): 0028's nil test `*r == nil` for an `errors.Unwrap` result was rejected by two existing rules (interface references cannot be dereferenced; `r == nil` is "never nil"). Implemented exactly the design's form: `*r == nil` / `*r != nil` on an interface reference compares the designated interface with nil; nothing else may dereference it. T5 should state this in 0028.
- 2026-11-16 (T2): an error type (has `Error`) whose `Unwrap` has another signature is rejected, so Go-style `Unwrap() error` cannot silently drop out of chains; `Unwrap` on non-error types is unrestricted.
- 2026-11-16 (T2): `os.PathError.Is` and `strconv.NumError.Is` removed in favor of Go's `Unwrap` (same `errors.Is` results; TestStdDifferentialErrors).
- 2026-11-16 (T2, deviation): acceptance asked for a `// gocompat` error_chain.go, impossible with 0028's syntax; the fixture records its Go twin instead (as T3's acceptance does). Plan change request below to reword it.

- 2026-11-16 (T3): `errors.As[T]` is a checker rewrite (in a two-value assignment) into `errors.__gbc_asWalk(err, <type-switch matcher>).(T)`: the walk is ordinary prelude code and the borrowing comma-ok assertion supplies the zero-value rule and the borrow of err. A generic prelude function was not possible: archetype checking rejects assertions to a type parameter and comma-ok to a type without a zero value.

- 2026-11-16 (T4): the translator now writes `(*x) == nil` for every borrowed interface variable compared with nil (previously such comparisons were rejected by GBC as "never nil"); corpus output unchanged.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- 2026-11-16 (T2, open): reword T2 acceptance 1 from "(// gocompat) ... identical to go run" to "output identical to the equivalent Go program recorded in the fixture": `Unwrap() ref[error]`, ref receivers and `errors.Is(&err, &target)` are not Go syntax.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Read 0005 (failed borrowing comma-ok assertions refer to a static zero `T`) and 0014 (no `Unwrap` chains because interface methods could not return borrows, lifted by M10).
- Wrote 0028, the plan and five tasks; approved.

### Session 2: 2026-11-16, implementation (T1)
- `%w` in `fmt.Errorf`: checker (one `%w`, owned operand, Join rejected), lowering (operand converted to an owned error, formatted, moved into `__gbc_errorWrap`), runtime (`%w` formatting, identity of both error types).
- Fixtures: run error_wrap (gocompat), error_wrap_drop; fail error_wrap, error_wrap_move. limitations, gbc_vs_go and testing.md updated.

### Session 3: 2026-11-16, implementation (T2)
- Unwrap protocol, errors.Unwrap, errors.Is through chains; PathError/NumError unwrap; `*r == nil` on interface references; Unwrap signature check.
- Fixtures run/error_chain (Go twin), fail/error_chain, fail/error_chain_types; TestStdDifferentialErrors.

### Session 4: 2026-11-16, implementation (T3)
- errors.As[T] via checker rewrite + prelude walk; run/error_as (Go twin), fail/error_as, fail/error_as_borrow.

### Session 5: 2026-11-16, implementation (T4)
- Translator patterns for Unwrap methods, errors.Unwrap borrows and errors.As; translate/errwrap.go + fail/errwrap.go.

### Session 6: 2026-11-16, implementation (T5)
- 0028 implemented + Tests, porting checklist, README; make fuzz 120s clean. Milestone ready for close-out.
