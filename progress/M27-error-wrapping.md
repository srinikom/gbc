# Progress: M27-error-wrapping

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 done (298aa49).
- **Next action:** T2 (Unwrap protocol for user types and the stdlib, errors.Unwrap, errors.Is through chains).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): `errors.As[T](&err)` returns `(ref[T], bool)` like a borrowing comma-ok assertion; the translator rewrites Go's `errors.As(err, &target)` (0028 decisions 5-6).
- 2026-11-16 (planning, human): one `%w` per `Errorf`; multiple `%w` and `errors.Join` rejected (0028 decision 1).
- 2026-11-16 (planning): "nothing wrapped" is a reference to a nil error (a nil field or the runtime's static nil error), mirroring the static zero value of failed comma-ok assertions (0005).

- 2026-11-16 (T1): `%w` errors are a separate prelude type `__gbc_wrapError` (printed as Go's `*fmt.wrapError`), not errorString with an extra field: `%#v` of `errors.New` values must stay `&errors.errorString{s:"..."}`. Both types carry an identity (first field) and `gbc_err_eq` compares it for either.
- 2026-11-16 (T1): with a non-constant format `%w` prints like `%v` and nothing is wrapped (the operand is only borrowed); documented in docs/limitations.md.
- 2026-11-16 (T1): a package-level error may wrap only `errors.New`/`fmt.Errorf` values or package-level errors, so sentinel copies (`__gbc_errorCopy`) can copy the whole chain and goroutines may share it.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Read 0005 (failed borrowing comma-ok assertions refer to a static zero `T`) and 0014 (no `Unwrap` chains because interface methods could not return borrows, lifted by M10).
- Wrote 0028, the plan and five tasks; approved.

### Session 2: 2026-11-16, implementation (T1)
- `%w` in `fmt.Errorf`: checker (one `%w`, owned operand, Join rejected), lowering (operand converted to an owned error, formatted, moved into `__gbc_errorWrap`), runtime (`%w` formatting, identity of both error types).
- Fixtures: run error_wrap (gocompat), error_wrap_drop; fail error_wrap, error_wrap_move. limitations, gbc_vs_go and testing.md updated.
