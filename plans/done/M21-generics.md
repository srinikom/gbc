---
id: M21-generics
title: Generics
status: done
priority: 21
shipped: 2026-11-15
summary: Monomorphized type parameters with ownership-aware constraints, cmp package
---

# M21: Generics

## Goal
Type parameters on functions and types with ownership-aware constraints;
move/copy/cleanup decided per instantiation; monomorphized C with
deterministic names; Go type sets, `comparable`, constrained methods;
translator support.

## Acceptance (milestone)
- Proposal; compile-pass/fail fixtures per constraint; code-size and compile-time tracking.

## Design
[0023-generics](../../docs/design/0023-generics.md).

## Decisions
- Monomorphization by cloning the declaration's syntax per instance; definition-site checking with archetypes, so an unconstrained `T` may own resources (no copies, no zero value).
- Constraints `any`, `comparable`, new `copyable`, Go type sets with `~` and methods; type arguments must be owned types; no lifetime parameters on generic declarations.
- New stdlib `cmp`; the translator keeps type parameters.

---
## Retrospective
- **Shipped:** generic functions and types (methods with receiver type parameters), inference from arguments (untyped constants default, partial explicit lists), errors at the definition, instances of a failing declaration not re-checked, errors in instances name the instantiation; cross-package generics; translator support.
- **Surprises:** `fmt` of recursive types overflowed the checker's stack (found by `FuzzCompile`); uninitialized values of types without a zero value got a specific diagnostic; `take`/`clone` hints only where they exist.
- **Evidence:** fixtures `generics` (gocompat), `generics_own`, `pkgs/run/generics` (matches Go), two fail files, translator corpus entry; benchmark `generics` (≈ 1.4× Go: slice bounds/move bookkeeping in the sift loop); FuzzCompile 2.3M executions clean.
- Commits: `a8435be`, `cdf5d10`, `7bb9620`.
