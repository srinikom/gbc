---
id: M59-generic-and-map-borrows
title: Borrow directives on generics, and borrows of map entries, in Go source
status: queued
priority: 59
summary: //gbc:borrows on generic types and //gbc:result borrows on generic functions are accepted, and Go code can borrow a map entry (a pointer or slice into a map value) under GBC's rules
---

# M59: Generic borrows and map-entry borrows in Go source (idea)

Queued 2026-12-04 (human, reviewing the M53 findings).

## Background
`//gbc:borrows` (M48) is rejected on generic types and `//gbc:result
borrows` on generic functions, though GBC syntax writes both (0026
borrowing generics, lifetimes after the type parameters). Borrows of
map entries have no Go form. A type parameter that must stay `any`
when there is no move to mark is inferred `copyable`. The fail and run
fixtures needing these stay in `testdata/gbcsyntax` (M53 T6).

## Goal
The two directives work on generic declarations, lowering to the
lifetime parameters 0026 defines; Go code borrows a map entry where GBC
allows it; the affected gbcsyntax fixtures convert to Go.

## Open questions
- Where lifetimes go relative to type parameters in the lowering, and
  how instantiation in Go-input callers names them.
- Map-entry borrows: which Go expressions (`&m[k].f` is not Go; a map
  of pointers, or a method on the map type) and what the borrow
  freezes (the map, or the entry).
- The inferred-`copyable` type parameter: a directive to keep `any`,
  or inference from use.
