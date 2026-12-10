---
id: M106-reflect-api-gaps
title: reflect API gaps for decoders
status: queued
priority: 83
summary: The reflect API the corpus decoders reach after M92 (MapKeys, Implements, NumMethod, MapOf/SliceOf/ArrayOf, AssignableTo, Convert, FieldByIndex, Comparable), and a design for Value.Addr with pointer-method calls
---

# M106: reflect API gaps for decoders

Queued 2026-12-09 (split from M92's planning; design 0075 "Corpus
impact"). Not planned or approved yet.

## Goal
After M92 removes the `reflect-setter` blocker class, the corpus
decoders stop at reflect API GBC's library does not have (0075 "Corpus
impact"): BurntSushi/toml needs `Type.Implements`, `NumMethod`,
`Comparable`, `FieldByIndex`, `MapKeys`, `Pointer`, and `Value.Addr`
with pointer-receiver method calls through `Interface()`
(`Unmarshaler`, `TextUnmarshaler`, `encode.go:768`, `decode.go:611`);
mitchellh/mapstructure needs `reflect.MapOf`/`SliceOf`/`ArrayOf`
(810, 979, 1083, 1160), `MapKeys`, `AssignableTo`,
`Convert`/`ConvertibleTo`; google/go-querystring needs
`Type.Implements` (encode.go:189). Add the read-only and
type-constructor API with differential tests against Go, and design
`Value.Addr` with pointer-method calls separately.

## Open questions (planning)
- `Value.Addr` and calling pointer-receiver methods on a reflected
  place through `Interface()`: needs a mutable interface borrow of a
  `MutValue`'s place, a soundness question for the human (0075
  "Unresolved questions").
- `MapOf`/`SliceOf`/`ArrayOf`: run-time type descriptors built at run
  time (interning, lifetime of the descriptors) in GBC's runtime.
- `Convert` between named types and its panics; `MapKeys` order
  (GBC's map iteration order vs Go's unspecified order).
- Whether mapstructure's in-place-or-new across functions (`decodeMap`)
  and a cloning `SetMapIndexFrom` belong here.

## Depends on
- M92 (build-then-store). M97 for toml's borrowing structs (corpus
  payoff only).
