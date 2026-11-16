---
id: M29-generic-stdlib
title: Generic sort and slices library
status: queued
priority: 29
summary: Rewrite the sort/slices compiler built-ins as generic GBC library code
---

# M29: Generic sort and slices library (draft)

Split out of M24 in the 2026-11-16 planning session. Depends on M24 T3
(constraints that refer to type parameters).

## Goal
`sort` and `slices` become generic GBC code under `stdlib/_src` instead of
compiler built-ins with per-type C helpers (0014), so they gain Go's full
signatures and the compiler loses special cases.

## Open questions (resolve before activating)
- Keep the built-ins where the generic code is slower (`bench/textproc.go`, `bench/generics.go`), or accept a bounded slowdown?
- Stable vs unstable sorts: keep GBC's always-stable sorts (0014) or match Go's unstable `sort.Slice` order?

Tasks are written when this plan is activated, not before.
