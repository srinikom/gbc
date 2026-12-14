---
id: M9-maps
title: Maps
status: done
priority: 9
shipped: 2026-11-13
summary: Owned hash maps with borrow-checked entry access and insertion-order iteration
---

# M9: Maps

## Goal
An owned hash map with borrow rules for lookups and iteration.

## Acceptance (milestone)
- Proposal plus fixtures.

## Design
[0007-maps](../../docs/design/0007-maps.md).

## Decisions
- Maps are owned (moved; `clone` deep-copies); lookups borrow the key, inserts move it.
- `&m[k]` / `mut(m[k])` borrow entries (a loan on the whole map); writes through `m[k].f` panic on a missing key; nil-map inserts panic as in Go.
- Iteration is in insertion order and holds a borrow of the map for the loop (`range mut(m)` for mutable values); `fmt` sorts keys like Go.
- Keys: booleans, numbers, strings, and arrays/structs of them.

---
## Retrospective
- **Shipped:** `make`, literals, `len`, `delete`, comma-ok (`v, ok := m[k]`, `r, ok := &m[k]`), inserts/op-assign/`++`, same-key in-place `append`. Runtime: dense entry array plus open-addressing index in generated C over `gbc_alloc`.
- **Surprises:** `t := s; s = append(s, 2)` was not reported as a use after move (append-in-place is now an update); returning a reborrow through a `ref[map]` parameter was a false positive; fuzzing found two pre-existing crashes (`fmt--`, `make.A()`: package and builtin names reached IR undiagnosed); assignments to non-addressable names now say "cannot assign to".
- **Evidence:** 2 run fixtures (`maps.go` gocompat), 2 panic fixtures, 2 fail fixtures (41 annotations); all 113 compiling line-deletion mutants produce valid C; sanitizer and 2.5-minute fuzz runs clean; `maps` benchmark ≈ 1.35× faster than Go.
- Commits: `1722961` (proposal), `69a169a`, `cd8b2c0`.
