---
id: M24-borrowing-generics
title: Borrowing generics
status: done
approved: 2026-11-16
shipped: 2026-11-16
priority: 24
summary: Lifetime parameters on generic declarations; constraints that refer to type parameters, core-type inference
---

# M24: Borrowing generics

## Goal
Generic code can borrow: generic iterators, cursors and views over generic
data (`Iter[T any, a lifetime]`), and generic functions with precise
reference results. Constraints written in Go's usual shapes
(`[S ~[]E, E cmp.Ordered]`, `[T Lesser[T]]`) compile.

## Design
[0026-borrowing-generics](../../docs/design/0026-borrowing-generics.md).
Decisions taken in the 2026-11-16 planning session: lifetimes on generic
declarations with type arguments kept owned; constraints using type
parameters included; borrowed type arguments not planned; generic function
values and `sort`/`slices` as library code split out (M28, M29).

## Depends on
M23 T1 (translator borrowing structs) for T4.

## Constraints
- Type arguments stay owned; the archetype rules of 0023 do not change.
- Lifetime errors in generic code are reported once, at the definition.
- No regression in `bench/generics.go` run time, code size or `BenchmarkCompile` (docs/performance.md).

## Out of scope
Borrowed type arguments; generic function values (M28); generic library
`sort`/`slices` (M29); generic methods and aliases.

## Acceptance (milestone)
- `make check` green; new run fixtures clean under `make sanitize`.
- 0023 "Limitations" and [docs/limitations.md](../../docs/limitations.md) updated; [gbc_vs_go.md](../../docs/design/gbc_vs_go.md) and [gbc_vs_rust.md](../../docs/design/gbc_vs_rust.md) updated; 0026 set to `Status: implemented (M24)`.

## Tasks
In `M24-borrowing-generics.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|

---
## Retrospective
- **Shipped:** lifetime parameters after type parameters on generic functions and types (`Iter[T, a]`), borrow checking of generic borrowing code through archetype instances, constraints that refer to type parameters (`~[]E`, `~map[K]V`, `Lesser[T]`, `cmp.Ordered` with core-type inference), and translation of generic Go structs that borrow.
- **Surprises:** a memory-safety hole predating M24: `&S{...}` of a borrowing struct was accepted and could use freed memory; fixed as maintenance (`223dbf2`) with fail fixture `borrow_box_lit.go`. An intermittent LeakSanitizer report in two concurrency fixtures was traced to the scheduler and fixed in M25 T1 (`d4bd349`). Some 0026 forms are not Go syntax, so the T3 run fixture was split.
- **Evidence:** `run/generics_borrow`, `run/generics_constraints` (gocompat), `run/generics_constraints_gbc` (checked against a Go twin), five fail fixtures, `translate/generic_iter`; no regression in `bench/generics.go` or `BenchmarkCompile`; `make fuzz FUZZTIME=120s` clean.
- **Decision confirmed at close-out (2026-11-16):** the split of T3's run fixture into a gocompat file and a GBC-only file checked against a hand-written Go program.
- Commits: `01c4106`, `f18ea5c`, `dd6d30e`, `1350d25`, `29eed90`.
