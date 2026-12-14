---
id: M38-go-language-gaps
title: Go language gaps and range-over-func iterators
status: done
approved: 2026-11-21
shipped: 2026-12-03
priority: 38
summary: Local type declarations, keyed array/slice literals, new(expr), errors.AsType and clear (0033), and range-over-func iterators with the iter package and library iterators (0034)
---

# M38: Go language gaps and range-over-func iterators

Queued 2026-11-21 from the Go by Example run (M37 has the table);
planned in the 2026-11-21 planning session.

## Retrospective
Closed 2026-12-03 (human, on branch `go-compatible-directives`: plans not part of the branch are closed or moved back to queued). All work was done 2026-11-21; the close-out was pending since.
- **Shipped:** local type declarations (T1), keyed array/slice literals (T2), `new(expr)`, `errors.AsType` and `clear` (T3), range-over-func iterators with the `iter` package, returned iterators and `defer` in loop bodies (T4), library iterators in slices, maps and strings (T5), and their translation from Go plus Go by Example flips (T6).
- **Results:** milestone acceptance met at T6: arrays, custom-errors, maps, struct-embedding and sorting-by-functions `ok`, range-over-iterators `ok flags=-rc`, pointers `shape` (it prints a random address in Go, so no run can match: a recorded deviation); 0033 and 0034 implemented; `make check`, `make gobyexample`, `make sanitize` (affected fixtures), FuzzCompile and FuzzTranslate 120 s green.
- **Surprises:** a returned iterator needed a heap environment owned by the func value (0034 implementation notes); map keys are yielded as copies, narrowing 0034 decision 2; `iter.Seq[T]` was kept rather than mapped to `iter.Seq[ref[T]]` (Go iterators yield copies). Ranging over a map keyed by a type parameter and using the key as a value does not translate (limitations).
- **Follow-ups:** none planned; the map-key limitation stays in docs/limitations.md.
- Commits: `a1f8fbc` (T1), `d06d06e` (T2), `105994c` (T3), `49851ae` (T4), `fff72e7` (T5), T6 (`40cd0cb`, `1226492`).

## Goal
GBC accepts the Go features Go by Example's arrays, sorting-by-functions,
struct-embedding, pointers, custom-errors, maps and range-over-iterators
use, and the translator maps them, so those examples match `go run`.

## Design
[0033-go-language-gaps](../../docs/design/0033-go-language-gaps.md) and
[0034-iterators](../../docs/design/0034-iterators.md) (both
`Status: accepted`). Decisions taken in the 2026-11-21 planning session:
- **Local types in the compiler** (block scope, no methods, may use the
  enclosing type parameters; lowered by hoisting).
- **Iterators in M38**, with their own design doc; `iter.Seq[V]` is a
  borrowing function type, collections lend `ref[T]` elements, the loop
  body is a borrowing closure; `iter.Pull` out of scope.

## Constraints
- Every new rule has run and fail fixtures; no borrow-checker rejection
  weakened (iterating a collection still borrows it for the loop).
- Range-over-func lowering preserves Go semantics for every exit
  (break, continue, return, labels, goto, panic, defer).
- Depends on M37 (corpus manifest); M41's `maps` builds on T5.

## Out of scope
`iter.Pull`, methods on local types (illegal in Go), moving elements
out through `mut` yields (0034 unresolved).

## Acceptance (milestone)
- `make gobyexample`: arrays, pointers, custom-errors, maps,
  struct-embedding, range-over-iterators and sorting-by-functions `ok`
  (spawning-processes stays rejected for M40).
- Run and fail fixtures for 0033 and 0034; `make check`, `make sanitize`
  green; FuzzCompile and FuzzTranslate 120 s clean.
- 0033 and 0034 `Status: implemented (M38)`; 0001, 0004, 0016, 0018,
  0023, gbc_vs_go, `docs/limitations.md`, `docs/testing.md` updated.

## Tasks
[M38-go-language-gaps.tasks.yaml](M38-go-language-gaps.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Local type declarations (0033 decision 1): scope, hoisting with type parameters, `%T` names, diagnostics; fixtures | — |
| T2 | Keyed array/slice literals (decision 2): Go's index rules, zero-filled gaps, no-zero-value rejection; fixtures | — |
| T3 | `new(expr)`, `errors.AsType`, `clear` (decisions 3–5); fixtures | — |
| T4 | Range-over-func (0034 decisions 1, 3–5): `iter` package, Seq/Seq2/Seq0, body closure lowering for every exit, protocol panic, defer; fixtures; sanitize | — |
| T5 | Library iterators (0034 decision 6): `slices.All/Values/Backward/Collect/Sorted`, `maps.Keys/Values/All/Collect`, `strings.SplitSeq/FieldsSeq/Lines` | T4 |
| T6 | Translator: local types pass-through, keyed literals, `[...]` arrays, `new(expr)`, `AsType` mapping, `iter.Seq[T]` → `iter.Seq[ref[T]]`; manifest flips; docs; fuzz; milestone acceptance | T1, T2, T3, T5 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
