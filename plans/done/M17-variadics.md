---
id: M17-variadics
title: Variadic functions
status: done
priority: 17
shipped: 2026-11-14
summary: "...T as borrowed views, implicit boxing of basic values, run-time fmt formats"
---

# M17: Variadic functions

## Goal
`func f(xs ...T)` and `f(s...)`; decide owned vs borrowed; non-Copy arguments
cleaned up on panic; `...` with views; user-written `Printf`-style wrappers
over `any`.

## Acceptance (milestone)
- Proposal with the owned-vs-borrowed decision; fixtures for moves, borrows and cleanup; translator maps Go variadics.

## Design
[0019-variadics](../../docs/design/0019-variadics.md).

## Decisions
- `...T` is a borrowed (shared) view: a temporary array for `f(a, b)`, a borrow for `f(s...)`.
- Booleans, numbers and strings box implicitly into interfaces.
- `fmt` accepts run-time formats and `args...` spreads.

---
## Retrospective
- **Shipped:** variadic methods, literals and function types; `go`/`defer` of variadic calls rejected; Go's MISSING/EXTRA/bad-verb rules in the runtime formatter; the translator keeps read-only variadic parameters as `...T` and stops generating `_box_T` helpers.
- **Evidence:** fixtures `variadic` (gocompat), `variadic_drop`, three fail files, a translator corpus entry.
- Commit: `51037d6`.
