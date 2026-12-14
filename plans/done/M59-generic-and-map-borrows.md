---
id: M59-generic-and-map-borrows
title: Borrow directives on generics, and borrows of map entries, in Go source
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 8
summary: //gbc:borrows on generic types and //gbc:result borrows on generic functions are accepted, and Go code can borrow a map entry (a pointer or slice into a map value) under GBC's rules
---

# M59: Generic borrows and map-entry borrows in Go source

Queued 2026-12-04 (human, reviewing the M53 findings). Approved
2026-12-05 under the human's delegation (delegated by the human).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** `//gbc:borrows` and `//gbc:result borrows` on generic declarations (T1); `//gbc:result` returning map entries holding pointers or slices, freezing the map (T2); `//gbc:any T` (T3); gbcsyntax rescan (T4). Design 0045.
- **Results:** run fixtures matching `go run`, fail and adversarial fixtures for insert/overwrite/delete/clear/move/reassign during an entry borrow; sanitize green; full test suite green on the merge at fb00998.
- **Surprises:** a missing key panics at the return where Go returns nil (safe, documented). `Pair[K, V]` was wrongly rejected as "cannot be used as a type here" (fixed).
- **Follow-ups:** a `//gbc:borrows` constructor called with a caller's parameter makes it owned ("used after it was moved") → translator gap; "add //gbc:clone" advice offered for `any`-constrained type parameters.
- Commits: 5148e41 (as merged: see git log `M59-generic-and-map-borrows/`).

## Background
`//gbc:borrows` (M48) is rejected on generic types and `//gbc:result
borrows` on generic functions, though GBC syntax writes both (0026
borrowing generics, lifetimes after the type parameters). Borrows of
map entries have no Go form. A type parameter that must stay `any`
when there is no move to mark is inferred `copyable`. The fail and run
fixtures needing these stay in `testdata/gbcsyntax` (M53 T6).

A probe (2026-12-05) showed that the translator already lowers generic
borrowing structs it infers (0026, "Accepted examples") and already
infers local entry borrows (`v := m[k]` of a non-copyable value is
`&m[k]`; `p := m[k]` of a `*T` value written through is `mut(m[k])`),
and the checker rejects a map write while one is live. What is missing:
the two directives on generic declarations, and a function result that
borrows a map entry (`return r.byName[k]` is "not data of r"; a box
field `return r.one` fails to lower too).

## Goal
The two directives work on generic declarations, lowering to the
lifetime parameters 0026 defines; Go code borrows a map entry where GBC
allows it; the affected gbcsyntax fixtures convert to Go.

## Design
[0045-generic-and-map-borrows](../../docs/design/0045-generic-and-map-borrows.md)
(`Status: accepted`, delegated).

## Decided (2026-12-05, delegated)
- **Where lifetimes go, and how Go callers name them** (open question
  1): after the type parameters (0026 decision 1), in type and function
  declarations alike, including generic constructors of `//gbc:borrows`
  structs; a narrowed function's lifetime avoids type-parameter names.
  Go callers never name lifetimes: instances elide them and the checker
  infers them (0045 decisions 1-4). Type arguments stay owned (decision
  5), so a `T` never stands for a borrow.
- **Map-entry borrows** (open question 2): the Go forms are locals bound
  to an entry (already inferred) and, new, `//gbc:result borrows(x)`
  results that are `x[k]` or `x.f[k]` entries holding a pointer or a
  slice (or places inside them); struct-valued entries have no Go form.
  The borrow freezes the whole map, as 0007 already checks (0045
  decisions 6-8). A missing key panics at the return (references are
  never nil): safe, and documented as a difference from Go.
- **The inferred-`copyable` type parameter** (open question 3): a
  directive, `//gbc:any T`, pins the constraint `any` (0045 decision 9).
  It only makes the checker report the copy in the generic body; it
  never accepts more. Inference from use was not chosen: a library
  package has no instantiations to infer from.

## Constraints
- The translator never weakens a GBC check; every new acceptance has a
  fail fixture for its unsafe neighbour, in Go, in
  `testdata/fail/adversarial.go` where it is a would-be dangling borrow:
  map insert, assign, delete, clear, move and reassign while an entry
  result is live; a generic borrowing struct outliving its source; a
  generic result outliving or aliasing its source; a borrowing struct as
  a type argument.
- A rule that could accept a dangling borrow the checker cannot rule
  out is not adopted: "decision needed (soundness)" in Progress.
- Deterministic output; diagnostics at Go positions in user words.

## Out of scope
Returning borrows of struct-valued map entries; inferring map-entry
results without the directive; disjoint entry borrows; borrowed type
arguments (0026 unresolved).

## Acceptance (milestone)
- `//gbc:borrows` (and `//gbc:borrows k v`) on generic types,
  generic constructors, and `//gbc:result borrows(...)` on generic
  functions translate and run (run fixture matching `go run`), with
  fail fixtures for the unsafe neighbours.
- `//gbc:result borrows(x)` results that are map entries (pointer and
  slice values, through a map parameter or a field of the source)
  translate and run; inserting, deleting, clearing, moving or
  reassigning the map while such a result is live is rejected.
- `//gbc:any T` keeps a type parameter `any`; the copy is reported in
  the body.
- The gbcsyntax fixtures the new forms express are converted (or the
  reason they stay is recorded).
- 0045 implemented; 0007, 0026, 0040 lists, docs/directives.md,
  docs/gbc-syntax.md, docs/limitations.md, docs/testing.md updated.
- gofmt, `go vet ./...`, roadmap check and the translate, directive and
  driver fixture tests green per task; full `make check` by the
  coordinator on merge.

## Tasks
[M59-generic-and-map-borrows.tasks.yaml](M59-generic-and-map-borrows.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `//gbc:borrows` on generic types (with named lifetimes and generic constructors) and `//gbc:result borrows` on generic functions; translate, run, fail and adversarial fixtures; directives docs | — |
| T2 | `//gbc:result borrows(x)` results that are map entries (pointer and slice values; box fields of the source); run, fail and adversarial fixtures; 0007 amended | — |
| T3 | `//gbc:any T`: keeps a type parameter `any`; directive validation, translate/fail and fail fixtures | — |
| T4 | Convert the gbcsyntax fixtures the new forms express; doc sweep (limitations, gbc-syntax, 0026, 0040, testing) | T1, T2, T3 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
