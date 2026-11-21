---
id: M38-go-language-gaps
title: Go language gaps found by Go by Example
status: queued
priority: 38
summary: Local type declarations, keyed array/slice literals, new(expr), errors.AsType, clear, and range-over-func iterators, so the Go by Example programs that use them build and translate
---

# M38: Go language gaps (draft)

Queued 2026-11-21 from the Go by Example run (M37 has the table).
Each item below is rejected by GBC itself, not only by the translator.

## Goal
| Feature | GBC today | Examples |
|---|---|---|
| Local type declarations (`type Person struct{...}` inside `main`) | "local type declaration (declare types at package level) is not supported" | sorting-by-functions, struct-embedding |
| Keyed array/slice literals (`[...]int{100, 3: 400, 500}`) | "indexed elements in slice/array literals is not supported"; the translator also emits a `[...]` array as `[expression]int` | arrays |
| `new(expr)` (Go 1.26: `p := new(42)`) | "42 is not a type" | pointers |
| `errors.AsType[*E](err)` (Go 1.26 generic) | "errors.AsType can only be called directly", "invalid index" | custom-errors, spawning-processes |
| `clear(m)` / `clear(s)` builtin | "undefined: clear" | maps |
| Range-over-func iterators (`iter.Seq[T]`, `for x := range lst.All()`) | `iter` missing; a closure capturing `lst` can't outlive the borrow | range-over-iterators |

## Open questions (resolve before activating)
- **Local types:** only hoisting (rename to avoid clashes, no capture of
  type parameters) or real local scope? Methods are not allowed on local
  types in Go, so hoisting may be enough, and the translator could do
  it without a language change.
- **Keyed literals:** arrays only, or slices too (zero-fill the gaps:
  needs a zero value for the element type, which not every GBC type has).
- **`new(expr)`:** a `box` of the value; interacts with 0001 (`*T` is
  an owning box)?
- **`errors.AsType`:** fits 0028's `errors.As` shapes (only right after a
  declaration, as a whole `if` condition)?
- **Iterators:** the biggest item. The `yield` closure borrows the
  collection for the loop's duration (a scoped, non-escaping closure);
  `iter.Seq[T]` as a borrowing function type needs a lifetime; `break`
  from the loop body. Probably its own design doc, and possibly its own
  milestone.
- **Design doc.** One proposal for the small items, a separate one for
  iterators?

Tasks are written when this plan is activated, not before.
