---
id: M10-lifetimes
title: Lifetime annotations
status: done
priority: 10
shipped: 2026-11-13
summary: "[a lifetime] parameters, ref[T, a], borrowing structs, precise provenance, split"
---

# M10: Lifetime annotations

## Goal
`[a lifetime]` parameters, `ref[T, a]`, borrowing structs, precise
returned-reference provenance, multiple reference results, `split`, and
reference-returning closures, function values and interface methods.

## Acceptance (milestone)
- Proposal plus fixtures.

## Design
[0008-lifetimes](../../docs/design/0008-lifetimes.md).

## Decisions
- Lifetimes are declared as `[a lifetime]` type parameters and used as `ref[T, a]`; elided lifetimes keep the pre-M10 "borrows from all reference arguments" rule.
- Borrowing structs may declare `Drop` (destruction counts as a use); `split(v, i)` splits a view/mutview.

---
## Retrospective
- **Shipped:** loans for every local whose type holds references, inner loans for references to borrowing values, parameter origin pseudo-loans checked at returns and at stores behind `mut` parameters, call-site provenance and store effects from callee signatures, a flow-insensitive points-to relation so stores through references reach the owner.
- **Surprises (review):** reborrowing through an exclusive reference field must keep the outer reference borrowed (otherwise a lending iterator could hand out aliasing `mut` references); boxes of borrowing structs and owning method values over borrowing receivers were not rejected. All fixed and covered.
- **Evidence:** all pre-M10 fixtures unchanged except lifted "not supported yet" expectations; 3 run and 2 fail fixtures (50 annotations); all 112 compiling line-deletion mutants produce valid C; sanitizer and 2.5-minute fuzz runs clean; `tokenize` ≈ 1.35× faster than Go with a third of its peak memory. BenchmarkCompile ≈ 125 ms (32 fixtures).
- Commits: `7bd3764` (proposal), `5be6e94`, `2e072c8`, `6a44229`, `8994a7f`.
