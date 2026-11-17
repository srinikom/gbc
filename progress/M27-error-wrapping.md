# Progress: M27-error-wrapping

## Current State  (rewritten each session)
- **Closed 2026-11-16** (planning session, close-out): plan moved to `plans/done/`, retrospective in the plan; all decisions marked "human to confirm" were confirmed.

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
- 2026-11-16 (close-out, human): every decision above marked "human to confirm" is confirmed.
- 2026-11-16 (close-out, human): T2 plan change request approved (plan "Plan changes" table); the T2–T4 implementation decisions above confirmed; the "Go twin" fixture rule added to testdata/AGENTS.md.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- 2026-11-16 (T2, approved at close-out): reword T2 acceptance 1 from "(// gocompat) ... identical to go run" to "output identical to the equivalent Go program recorded in the fixture": `Unwrap() ref[error]`, ref receivers and `errors.Is(&err, &target)` are not Go syntax.

## Blockers
- (none)

## Log  (compacted at close-out, 2026-11-16)
- 6 sessions on 2026-11-16: one planning session (design and plan approved), one implementation session per task, close-out. Per-task details: the evidence in `plans/done/M27-error-wrapping.tasks.yaml` and the commits listed in the plan's retrospective.
