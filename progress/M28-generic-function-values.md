# Progress: M28-generic-function-values

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 done (explicit instances as function values).
- **Next action:** T2 (inference from the target function type).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): explicit instances and target-type inference, as in Go; translator passes through (0029, accepted).
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): an instance used as a value is recorded in Info.FuncVals under its base identifier (F of F[A], pkg.F[A]); Info.FuncValue(e) resolves every named-function value form for lowering and the checker.
- 2026-11-16 (T1): the gocompat fixture uses Copy type arguments: the translator borrows non-Copy parameters (string -> ref[string]) and then a function used as a Go func value no longer matches its type. This was already so for non-generic functions (`apply(xs, show)` with `show(s string)` fails to translate); fixing it (keeping owned parameters for functions used as values) is translator work for T3.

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

