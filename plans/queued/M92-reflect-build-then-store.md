---
id: M92-reflect-build-then-store
title: reflect build-then-store
status: queued
priority: 69
summary: An ownership rule for storing a reflect-built value into another Value's field (toml, yaml, mapstructure)
---

# M92: reflect build-then-store

Queued 2026-12-06: the human chose to defer this soundness question
from M91 to its own plan, designed for the human's review before
implementation (not delegated).

## Goal
Decoders such as BurntSushi/toml, yaml and mapstructure build a new
value with `reflect.New`, fill it through reflection, then store it
into another Value's field or element (`field.Set(v)`,
`slice.Index(i).Set(v)`, `m.SetMapIndex(k, v)`). Design 0057 (reflect
MutValue) has no ownership rule for moving such a built value in, so
the pattern is rejected. Design the rule: who owns the built value,
how `Set` consumes it, what happens to other Values derived from it,
with accepted and rejected examples and invariants.

## Open questions (planning, the human decides)
- Ownership of a `reflect.New` result and of Values derived from it
  (`Elem`, `Field`, `Index`) while it is being filled.
- Whether `Set`/`SetMapIndex`/`Append` consume the argument Value or
  copy it, and how the checker sees the consumption.
- Interaction with MutValue's affine rule (0057).

## Depends on
- M64-reflect-setters (done)

## Constraints
- Soundness decision: the design needs the human's approval (not
  covered by the delegation).
- Never weaken a borrow-checker rejection; run and fail fixtures.
