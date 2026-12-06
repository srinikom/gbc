---
id: M64-reflect-setters
title: Public reflect setters through an affine MutValue
status: queued
priority: 57
summary: reflect.MutValue made from a mutable borrow (navigation reborrows, setters drop the old value) for Set*, New, MakeMap, SetMapIndex, Addr
---

# M64: Public reflect setters through an affine MutValue

Queued 2026-12-05. **Decided by the human (2026-12-05):** option (a) of
design 0038 amendment A4 (progress/M42-reflection-encoding.md Blockers):
an affine `MutValue[a]`. Go's copyable `Value` with a run-time `CanSet`
flag is rejected (copies alias a mutable place). Not planned yet.

## Goal
Go's `Value.Set*`, `New`, `MakeMap`, `MakeSlice`, `Zero`, `SetMapIndex`
and `Addr` (~140 uses in toml, yaml.v3, mapstructure) need a mutable
Value. Add `reflect.MutValue[a]`, made from `mut[any, a]`: it is affine
(not Copy), navigation (`Field`, `Index`, `Elem`, map entries) takes a
`mut` receiver and returns a reborrow, and setters drop the old value.
It is the package-private write path json, xml and templates already
use (M42 T5/T7), made public with the same rules: only types whose zero
value is all zero bytes are created (`GBC_RT_ZERO`), `ref`/`mut` fields
are never written (`GBC_RT_REF`).

## Open questions (planning)
- Which calls (the corpus list in 0038 A4) and how translated Go code
  that uses `Value` for both reading and setting maps onto `Value` and
  `MutValue` (translator rule or rejection with a precise message).
- `DeepEqual` (used by tests in the corpus) in the same plan or not.
- Corpus target: toml, mapstructure, yaml.v3.

## Constraints
Never weaken a rejection; compile-pass and compile-fail fixtures
(aliasing attempts: two MutValues of one place, a MutValue outliving its
borrow); `make sanitize` green; differential tests against Go.
