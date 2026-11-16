---
id: M24-borrowing-generics
title: Borrowing generics
status: active
approved: 2026-11-16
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
