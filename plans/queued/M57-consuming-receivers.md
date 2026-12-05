---
id: M57-consuming-receivers
title: Consuming receivers and owning method values in Go source
status: queued
priority: 57
summary: A directive (likely //gbc:recv own) lets a Go method take ownership of its value receiver, so methods that consume their receiver, go v.M() of one, and owning method values (returning t.Len) can be written in Go source
---

# M57: Consuming receivers in Go source (idea)

Queued 2026-12-04 (human, reviewing the M53 findings).

## Background
In Go input a value receiver is always borrowed and `//gbc:recv` takes
only `ref` or `mut` (M48). A method that consumes its receiver
(a builder's `Build`, a handle's `Close` returning the resource), `go
v.M()` of such a method, and owning method values (`return t.Len`,
rejected with "write &t.Len") have no Go form; the fixtures that test
them stay in `testdata/gbcsyntax` (M53 T6, docs/limitations.md "Go input
cannot state these GBC constructs").

## Goal
Go code declares a consuming receiver and owning method values with a
directive (or inference), lowered to GBC's `own` receiver; the
gbcsyntax fixtures that only need this convert to Go.

## Open questions
- `//gbc:recv own` on the method, or inference from a move of the
  receiver in the body (and how a caller learns the receiver moved).
- Method sets and interfaces: does an `own` method satisfy an
  interface whose method Go callers call through a borrowed value.
- Owning method values: inference from escape, a directive on the
  expression, or both.
- Value receivers on a named slice type: settled as `ref`/`mut`
  receivers by a maintenance fix (61f1134). Left here (human, M53
  close-out 2026-12-04): `sort.Sort(byAge(people))` with `people` a
  `[]P` moves `people`, since the conversion moves; options were a
  borrow conversion to a named slice type with the same underlying type
  (like Go's `(*byAge)(&people)`, needs a design proposal) or a
  move-and-restore lowering (differs from Go if the sort panics and is
  recovered). Parameters of a named slice type are still inferred views.
