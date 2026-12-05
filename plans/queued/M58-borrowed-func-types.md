---
id: M58-borrowed-func-types
title: Function types with borrowed parameters and results in Go source
status: queued
priority: 58
summary: Go code can give a function type, closure or interface method borrowed parameters or results (func(ref[T]), iterators yielding references, closures returning borrows), so callbacks over borrowed elements, maps' iterators and sort callbacks can be written in Go
---

# M58: Borrowed function types in Go source (idea)

Queued 2026-12-04 (human, reviewing the M53 findings).

## Background
No directive gives a `func` type borrowed parameters or results. GBC
writes `func(ref[T])`, iterators yielding `ref[V]`, and closures or
interface methods returning references; Go input cannot. This keeps
callbacks over borrowed elements and closures returning borrows in GBC
syntax (M53 T6), and is why `maps` (iterators lending `ref[V]`) stays
GBC and why `slices`/`sort` callbacks taking `ref[T]` stay in
gbc-tagged files (M53 T3, T4 plan changes). A result borrowing a
variadic parameter is the same gap.

## Goal
A directive on a function type, a parameter of function type, or an
interface method states which parameters and results borrow; function
literals and iterators of that type lower accordingly; `maps` and the
gbc-tagged callback functions of `slices`/`sort` convert to Go.

## Open questions
- Syntax: on the named type (`//gbc:func ref(0) result borrows(0)`),
  on the parameter that has the type, or both.
- Unnamed function types in parameter lists and range-over-func
  iterators (`iter.Seq[*V]` yielding borrows).
- Interaction with M43 (thread-safe func types) and with interface
  methods returning references.
