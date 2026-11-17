# Progress: M28-generic-function-values

## Current State  (rewritten each session)
- **Closed 2026-11-17** (planning session, close-out): acceptance re-verified on 7306450 (`make check`, `make sanitize`, `make tsan` green); retrospective in the plan; plan moved to `plans/done/`.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): explicit instances and target-type inference, as in Go; translator passes through (0029, accepted).
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): an instance used as a value is recorded in Info.FuncVals under its base identifier (F of F[A], pkg.F[A]); Info.FuncValue(e) resolves every named-function value form for lowering and the checker.
- 2026-11-16 (T1): the gocompat fixture uses Copy type arguments: the translator borrows non-Copy parameters (string -> ref[string]) and then a function used as a Go func value no longer matches its type. This was already so for non-generic functions (`apply(xs, show)` with `show(s string)` fails to translate); fixing it (keeping owned parameters for functions used as values) is translator work for T3.
- 2026-11-16 (T2): the target type reaches a generic function value through checker.valueHint, set by expr0 for identifiers, selectors and index expressions (the hint argument of the other expression forms is untouched).
- 2026-11-16 (T2): generic calls infer from generic-function arguments last, as Go does: the parameter types already known instantiate the argument, and its instance signature binds the rest (Map(xs, Show) gets U from Show[T]'s result).
- 2026-11-16 (T2): composite literal elements and append's arguments are targets, as 0029 lists them, although Go rejects inference there; Go code never depends on it.
- 2026-11-16 (T3): the translator leaves the parameters of functions and methods used as values (any non-call use of their name) at Go's owned modes; this also fixes non-generic `apply(xs, show)` for `show(s string)`, which failed to translate before M28. A read-only variadic parameter still becomes GBC's ...T (the variadic fixture's `apply(sum)` needs it).
- 2026-11-16 (T3): method values of generic instances needed no checker change (0006 applies to instances as to any type); T3 added the fixtures.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed: `f := Show[int]` rejected ("generic function values are not supported"); a generic insertion sort rejected at `s[j], s[j-1] = s[j-1], s[j]` (moves out of a view for a type parameter); perf blocked (`kernel.perf_event_paranoid` = 4).
- Wrote the plan and tasks (and design 0029/0030 for M28/M29); approved by the human.

### Session: 2026-11-16, implementation (T1)
- Checker: genericFuncValue replaces the three "can only be called" rejections; lowering resolves instances through Info.FuncValue. New fixtures run/generic_func_values (gocompat), run/generic_func_values_own (owning storage, Go twin), fail/generic_func_values; TestGenericValueInstances. Docs 0023, limitations, gbc_vs_go adjusted (inference noted as T2).

### Session: 2026-11-16, implementation (T2)
- inferFromTarget (unifies the declared signature with the target, explains mismatches by position), inferFromGenericArg (reverse inference in generic calls); argsOnly no longer reports a second error for such arguments. Fixtures run/generic_func_infer (gocompat), run/generic_func_infer_own (Go twin), fail/generic_func_infer.

### Session: 2026-11-16, implementation (T3)
- Translator: valueFuncs / calledName; testdata/translate/generic_values.go. Fixtures run/generic_method_values (Go twin), fail/generic_method_values, by-value receiver case in fail/generic_func_values. Docs 0016, testing counts.

### Session: 2026-11-16, implementation (T4)
- Docs brought to the implemented state; fuzzing 120 s clean. M28 ready for close-out.

### Session: 2026-11-17, planning (close-out)
- Verified acceptance on HEAD, wrote the retrospective, moved the plan to plans/done/.

