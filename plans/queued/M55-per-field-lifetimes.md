---
id: M55-per-field-lifetimes
title: Per-field lifetimes in borrowing structs
status: queued
priority: 55
summary: The borrow checker tracks each lifetime parameter of a borrowing struct separately, so a struct holding borrows of two sources (Pair[k, v lifetime]) can lend each field for its own source's lifetime; then the Go-source directives for named lifetimes (//gbc:borrows k v, //gbc:lifetime k) land
---

# M55: Per-field lifetimes in borrowing structs (idea)

Queued 2026-12-04 from M53 T2 (human, accepting the recommendation on
P4 named lifetimes).

## Background
M53 proposal P4 asked for named lifetimes in Go source:
`//gbc:borrows k v` on a struct and `//gbc:lifetime k` on each borrowing
field, lowering to `type Pair[k, v lifetime] struct { key view[byte, k];
val view[byte, v] }`. The translator side works (draft:
`docs/drafts/M55-named-lifetimes.translator.patch`, fixture
`docs/drafts/M55-named-lifetimes.fixture.go.txt`, against 5a4ed87). But the GBC
borrow checker tracks a struct's lifetimes together (0008 unresolved
question "per-field precision"; limitations "one loan set per local"),
so even in GBC syntax `func (p ref[Pair[a, b]]) K() view[byte, a] {
return p.k }` is rejected ("cannot return a value borrowing from
lifetime b"). Named lifetimes therefore give nothing over one lifetime
until the checker changes.

## Goal
A borrowing struct's lifetime parameters are tracked separately: a
field typed with lifetime `a` lends for `a` only, and a value of
`Pair[a, b]` keeps both loan sets. Then the translator's named-lifetime
directives land with run and fail fixtures.

## Open questions
- How per-lifetime loan sets of a local interact with moves and
  reborrows of the whole struct (0008, 0025).
- Whether method receivers `ref[Pair[a, b]]` need explicit lifetime
  bounds, or inference from field types is enough.
- Which M53 lifetime fixtures (kept gbc-tagged under P7) convert once
  this lands.
