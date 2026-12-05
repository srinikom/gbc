---
id: M32-implicit-copy-borrows
title: Implicit borrows of Copy arguments
status: dropped
priority: 32
summary: A ref[T] parameter accepts a Copy value directly (an implicit borrow of a temporary), so library code can serve Copy and non-Copy callers with one signature
---

# M32: Implicit borrows of Copy arguments (draft)

Dropped 2026-12-05 (planning session, human): it only made hand-written GBC calls shorter (`slices.Contains(&ns, 3)`); users now write Go, the standard library is written in Go (M53 T3), and the translator writes the borrows.


Queued in the 2026-11-17 planning session (M29's T2 plan change).

## Goal
`slices.Contains`, `Index`, `BinarySearch`, `Max` and `Min` stayed
compiler built-ins in M29 because 0014 gives them Copy-dependent
signatures: `slices.Contains(&ns, 3)` but `slices.Contains(&ss, &"kiwi")`.
If a `ref[T]` parameter accepted a Copy argument by value (the compiler
borrows a temporary), one generic signature would serve both, and the
five could move to `stdlib/_src/slices`.

## Open questions (resolve before activating)
- Scope: only Copy arguments for `ref[T]` parameters, or 0014's wider
  open question ("implicit shared borrows of arguments for ref[T]
  parameters", `strings.Contains(s, "x")`), which changes call semantics
  language-wide?
- Results: `Max`/`Min` return `T` for Copy `T` today; with a `ref[T]`
  result, Copy callers would write `*slices.Max(&xs)`. Implicit
  dereference of Copy results, or keep two forms?
- Inside generic code, `T` is not known to be Copy: does the rule apply to
  type parameters (by constraint) or only after instantiation?
- Translator and diagnostics impact; compatibility with existing fixtures.
- Needs a design proposal (`docs/design/`).

Tasks are written when this plan is activated, not before.
