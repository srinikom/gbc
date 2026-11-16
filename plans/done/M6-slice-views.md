---
id: M6-slice-views
title: Slice views
status: done
priority: 6
shipped: 2026-11-13
summary: view[T]/mutview[T] borrowed sub-slices, copy, invalidation on growth
---

# M6: Slice views

## Goal
`view[T]`/`mutview[T]` borrowed sub-slices (`s[a:b]`, `mut(s[a:b])`), `copy`,
and invalidation on growth.

## Acceptance (milestone)
- Proposal plus compile-pass and compile-fail fixtures.

## Design
[0003-slice-views](../../docs/design/0003-slice-views.md).

## Decisions
- Views are spelled `view[T]` / `mutview[T]`; string slicing keeps copying; `split` deferred (came in M10).
- Direct Go compatibility of view-using code is not a goal: existing Go code goes through the M14 translator.

---
## Retrospective
- **Shipped:** types, `s[a:b]` / `mut(s[a:b])` borrows with run-time bounds checks, coercions (mutview→view, ref/mut of slice→view), implicit mutview reborrows, `copy`, `clone(view)`, range/len/index/fmt on views.
- **Evidence:** 2 run and 2 fail fixtures (34 annotations); mergesort benchmark with a Go twin in `bench/go/`; sanitizer and fuzz runs clean.
- Commits: `c1d2ef4` (proposal), `6fbdb95`, `ca557db`.
