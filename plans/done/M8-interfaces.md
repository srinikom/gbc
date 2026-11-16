---
id: M8-interfaces
title: Interfaces
status: done
priority: 8
shipped: 2026-11-13
summary: Owned and borrowed interface values, mut-marked methods, assertions, type switches, error
---

# M8: Interfaces

## Goal
Owned interface values (from boxes), borrowed `ref[I]`/`mut[I]`, `mut`-marked
mutating methods, embedding, borrowing assertions and type switches,
`error`/`any`/`errors.New`/`fmt.Errorf`, `Error`/`String` printing.

## Acceptance (milestone)
- Proposal plus fixtures.

## Design
[0005-interfaces](../../docs/design/0005-interfaces.md).

## Decisions
- Mutating interface methods are marked with a leading `mut` parameter (`Inc(mut)`); owned interface values come only from boxes.
- Assertions and type switches borrow (`x.(T)` is `ref[T]`, `x.(*T)` the same).
- `error`, `any`, `errors.New` and `fmt.Errorf` (no `%w`) included; `errors.New` via a GBC source prelude.
- Temporaries of `if`/`switch` init statements live until the end of the statement.

---
## Retrospective
- **Shipped:** interface types with `mut` markers and embedding, I→J conversions, dynamic dispatch via per-(type, interface) vtables, comma-ok, type switches (with `nil`, multi-type, default and mutable bindings), `panic(err)`.
- **Surprises:** `if v, ok := f().(T); ok` needed init-statement temporaries to live to the end of the statement; a cascading "cannot assign bool to invalid type" diagnostic was fixed.
- **Evidence:** 2 run fixtures (`errors.go` gocompat, identical to Go), 2 fail fixtures (38 annotations); every compiling line-deletion mutant of the new fixtures produces valid C; sanitizer and 2-minute fuzz runs clean; dispatch benchmark at parity with Go. BenchmarkCompile ≈ 63 ms/op (24 fixtures).
- Commits: `2a11725` (proposal), `4aaa7ad`, `131ca99`.
