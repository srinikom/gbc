---
id: M65-empty-non-nil-slices
title: Empty non-nil slices and maps
status: queued
priority: 57
summary: A static non-NULL sentinel with cap 0 for empty slices made by make or literals, so s == nil and json's [] / {} match Go
---

# M65: Empty non-nil slices and maps

Queued 2026-12-05. **Decided by the human (2026-12-05):** option (a) of
the M42 semantics question (progress/M42-reflection-encoding.md
Blockers): a non-nil empty sentinel. Needs an accepted amendment to
design 0024 (slices) before implementation. Not planned yet.

## Goal
GBC has no empty non-nil slice: `[]int{}` and `make([]int, 0)` are nil,
so `s == nil` is true where Go says false, and encoding/json writes
`null` where Go writes `[]` (maps: `null` vs `{}`). Give slices made by
`make` or a composite literal with no elements a static non-NULL pointer
with cap 0 that is never freed, so they compare non-nil as in Go.

## Open questions (planning)
- Every runtime path that tests `ptr == NULL` or frees `ptr` (drop,
  grow, append, copy, clone, slicing `s[:0]` of a nil vs empty slice,
  the C ABI of `[]byte`/`view[byte]` externs) must tell the sentinel
  from an allocation: list them and the tests that pin each.
- Maps: the same for `make(map[K]V)` and `map[K]V{}` (an empty map
  header), or slices only first?
- `reflect.Value.IsNil`, fmt's `%v` of nil vs empty (`[]` either way),
  json/xml encoders.
- Cost: a branch in drop/grow; measure on the M25 table.
- Remove "empty slices are nil" from docs/limitations.md and
  docs/gbc_vs_go.md.

## Constraints
Memory safety: the sentinel is never written, freed or grown in place;
`make sanitize` green over the whole run corpus; differential tests
against Go for nil vs empty slices and maps.
