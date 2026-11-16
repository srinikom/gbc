---
id: M7-closures
title: Closures
status: done
priority: 7
shipped: 2026-11-13
summary: Borrowing func closures, owning *func closures, function values, deferred literals
---

# M7: Closures

## Goal
Borrowing `func` closures, owning `*func` closures (`&func`), named functions
as values, and `defer func(){}`.

## Acceptance (milestone)
- Proposal plus fixtures.

## Design
[0004-closures](../../docs/design/0004-closures.md).

## Decisions
- Owning closures are `&func…` with type `*func(…)`; one borrowing `func` type (moved, reborrowed at calls).
- Deferred literals are created at exit (Go semantics for captured values).

---
## Retrospective
- **Shipped:** capture modes inferred from the lifted body, heap environments destroyed with the owning value, calls of function values, implicit reborrows. Borrow checker: NLL kill rule for overwritten references (admits `m = mut(m[i:])`).
- **Surprises:** fuzzing found a pre-existing crash on calling a package name or a no-value call (`fmt()`, `f()()`); fixed with diagnostics.
- **Evidence:** 1 run and 2 fail fixtures (30 annotations); callback benchmark with a Go twin. BenchmarkCompile ≈ 59 ms/op (22 fixtures).
- Commits: `608f2f0` (proposal), `db3054d`, `a5e8a70`.
