---
id: M27-error-wrapping
title: Error wrapping
status: done
approved: 2026-11-16
shipped: 2026-11-16
priority: 27
summary: "Single %w, Unwrap chains, errors.Is through chains, errors.As as a borrowing comma-ok"
---

# M27: Error wrapping

## Goal
Go's error wrapping works: `fmt.Errorf("…: %w", err)`, `Unwrap` methods,
`errors.Unwrap`, `errors.Is` through chains and `errors.As`, with every
error in a chain owned exactly once and inspection only borrowing.

## Design
[0028-error-wrapping](../../docs/design/0028-error-wrapping.md). Decisions
taken in the 2026-11-16 planning session: `errors.As[T](&err)` returns
`(ref[T], bool)` like a borrowing comma-ok assertion (the translator
rewrites Go's shape); one `%w` per `Errorf`, no `errors.Join`.

## Constraints
- Error identity (0014) is unchanged: sentinels keep their identity when wrapped.
- Destroying an error destroys its whole chain, also while unwinding (destructor counters).
- Behavior matches Go for every accepted program (gocompat fixtures; the translator handles the `errors.As` signature).

## Out of scope
Multiple `%w`, `errors.Join`, `As(any) bool` methods.

## Acceptance (milestone)
- `make check` green; new run fixtures clean under `make sanitize`.
- 0014 and 0015 (no longer "no `%w`/`Unwrap`/`errors.As`"), [docs/limitations.md](../../docs/limitations.md), [gbc_vs_go.md](../../docs/design/gbc_vs_go.md) and its porting checklist updated; 0028 set to `Status: implemented (M27)`.

## Tasks
In `M27-error-wrapping.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-11-16 | T2 acceptance 1: "(// gocompat) … identical to go run" replaced by "output identical to the equivalent Go program recorded in the fixture" (`Unwrap() ref[error]`, ref receivers and `errors.Is(&err, &target)` are not Go syntax) | human (close-out planning session) |

---
## Retrospective
- **Shipped:** `fmt.Errorf` with one `%w` (the operand moves in; sentinels keep their identity, also at package level); the `Unwrap() ref[error]` protocol, `errors.Unwrap` returning a borrow, `errors.Is` through chains (`os.PathError` and `strconv.NumError` unwrap like Go's); `v, ok := errors.As[T](&err)` as a borrowing comma-ok; translator patterns for `Unwrap` methods, `errors.Unwrap` and the two common `errors.As` shapes.
- **Surprises:** 0028's nil test `*r == nil` conflicted with two existing rules (no dereference of interface references; `r == nil` is "never nil"), so exactly that comparison was allowed. A generic prelude `errors.As` was impossible (archetypes reject assertions to a type parameter and comma-ok without a zero value), so the checker rewrites the call into a prelude walk plus a borrowing assertion. Go-style `Unwrap() error` would have silently dropped out of chains, so other signatures on error types are rejected. The `// gocompat` acceptance of T2 could not be met (0028's syntax is not Go). Writing the `errors.As` fixture showed that Go's `syscall.Errno` has `Temporary`/`Timeout` methods GBC's `os.Errno` lacks (follow-up candidate).
- **Evidence:** `run/error_wrap` (gocompat), `error_wrap_drop` (chains destroyed outermost first, also unwinding), `error_chain` and `error_as` (identical to the Go programs recorded in them); six fail fixtures; `TestStdDifferentialErrors`; `translate/errwrap` matches `go run`; `make sanitize` on the error/std fixtures and `make fuzz FUZZTIME=120s` (2.1M execs) clean.
- **Decisions confirmed at close-out (2026-11-16):** the `*r == nil` rule, rejecting other `Unwrap` signatures on error types, `Unwrap` replacing the stdlib `Is` methods, translator `(*x) == nil` for borrowed interface variables.
- **Lesson promoted:** fixtures in non-Go syntax record their Go twin (testdata/AGENTS.md).
- Commits: `298aa49`, `ed8308c`, `cccf488`, `6614ac1`, `12dcca6`.
