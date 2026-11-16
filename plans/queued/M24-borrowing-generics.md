---
id: M24-borrowing-generics
title: Borrowing generics
status: queued
priority: 24
summary: Lifetime parameters on generic declarations, borrow type arguments, self-referential constraints
---

# M24: Borrowing generics (draft)

## Goal
Lift the main limitations of 0023: type parameters together with lifetime
parameters, `ref`/`view`-typed type arguments, constraints that refer to type
parameters (`interface{ Less(T) bool }`), and generic function values.

## Open questions (resolve before activating)
- Lifetime bounds on type parameters (`T: 'a` equivalent) or a ban on storing borrow type arguments?
- Definition-site checking with archetypes for borrow type arguments: what may an archetype that might be a reference do?
- Generic function values: monomorphize at the conversion point, or dictionary passing?

Tasks are written when this plan is activated, not before.
