---
id: M57-consuming-receivers
title: Consuming receivers and owning method values in Go source
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 7
summary: //gbc:recv own lets a Go method take ownership of its value receiver; owning method values (return t.Len) and go v.M() of value receivers are inferred; sort.Sort(byAge(people)) lends people through a new GBC borrow conversion mut[byAge](mut(people))
---

# M57: Consuming receivers in Go source

Queued 2026-12-04 (human, reviewing the M53 findings). Planned
2026-12-05 under the human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** GBC borrow conversions `ref[T](r)`/`mut[T](r)` (T1); named slice conversions that only lend become borrow conversions, so `sort.Sort(byAge(people))` sorts in place (T2); `//gbc:recv own` consuming value receivers (T3); escaping method values inferred owning, `go v.M()` and `go f()` own (T4). Design 0044.
- **Results:** run fixtures matching `go run` (including a recovered panic in `Less`); full test suite green on the merge at 78c9ce9.
- **Surprises:** a consuming method's method value is rejected rather than made owning (0044 decision 4 revised: every call would consume the receiver).
- **Follow-ups:** `for _, g := range fs { g() }` over owning closures is rejected (indexing works) → translator gap; `sort.Reverse` needs an interface holding a borrow (out of scope); `recvMode`/`genSignatures` disagree on unnamed value receivers; "moved at line N" may cite an earlier move.
- Commits: 292de8e, 1bd8e00, dd39b6f, 5cd8aa6, 8f7652c.

## Background
In Go input a value receiver is always borrowed and `//gbc:recv` takes
only `ref` or `mut` (M48). A method that consumes its receiver
(a builder's `Build`, a handle's `Close` returning the resource), `go
v.M()` of such a method, and owning method values (`return t.Len`,
rejected with "write &t.Len") have no Go form; the fixtures that test
them stay in `testdata/gbcsyntax` (M53 T6, docs/limitations.md "Go input
cannot state these GBC constructs"). `sort.Sort(byAge(people))` with
`people` a `[]P` moves `people` (left here by the M53 close-out).

## Goal
Go code declares a consuming receiver with `//gbc:recv own`; owning
method values and `go v.M()` of value receivers are inferred; the
`sort.Sort(byAge(people))` idiom translates and runs as in Go; the
gbcsyntax fixtures that only need this convert to Go.

## Design
[0044-consuming-receivers](../../docs/design/0044-consuming-receivers.md)
(`Status: accepted`, delegated).

## Decided (2026-12-05, delegated)
- **Directive or inference for consuming receivers**: the directive
  `//gbc:recv own`, on value receivers only; a body that moves its
  receiver gets advice to add it (0044 decisions 1-2). Inference would
  turn callers' borrows into moves whenever the body changes.
- **Method sets and interfaces**: a consuming method cannot implement
  an interface method (an interface call borrows its receiver); GBC
  rejects the conversion and the translator words it in Go terms
  (decision 3).
- **Owning method values**: inferred from escape, in the positions
  where a function literal becomes an owning closure; a method value of
  a consuming method is always owning; a pointer-receiver method value
  on a Copy receiver is rejected when Go's sharing would be observable
  (decision 4). `go v.M()` of a value receiver becomes `go (&v.M)(...)`
  (decision 5).
- **`sort.Sort(byAge(people))`**: a borrow conversion `mut[T](r)` /
  `ref[T](r)` in GBC between types with identical underlying types
  (decision 6), used by the translator for named slice conversions that
  only lend (decision 7). The move-and-restore lowering is rejected (it
  differs from Go when the sort panics and is recovered).
- **`sort.Reverse`**: out of scope (needs an interface holding a
  borrow; decision 8).

## Constraints
- No borrow-checker or translator rejection is weakened; every new
  acceptance has the unsafe neighbour in a fail fixture.
- Translator output stays deterministic; diagnostics in Go words.
- Other agents work on M61 (translator) and M41 (stdlib) concurrently:
  focused translator edits, no reformatting of shared files.

## Out of scope
`sort.Reverse`; borrow conversions in translator output for non-slice
types; `go v.M()` of pointer-receiver methods; method expressions
(`T.M`).

## Acceptance (milestone)
- `//gbc:recv own` translates and runs (run fixture equal to `go run`),
  with fail and translate/fail fixtures for its rejections.
- `return t.Len`, a method value stored in a field and `go v.M()` of a
  value receiver translate and run; the Copy-sharing case is rejected.
- `sort.Sort(byAge(people))` translates and runs, printing what Go
  prints; a stored conversion is still rejected with today's advice.
- GBC-syntax run and fail fixtures for borrow conversions.
- gbcsyntax fixtures converted where only these constructs kept them
  GBC (`fail/recv_move`, `run/cleanup_paths`, `run/conc_scoped` where
  possible), the rest with their reasons.
- docs: 0044 implementation notes, 0006, 0040 lists, directives.md,
  gbc-syntax.md, limitations.md, testing.md.
- gofmt, `go vet ./...`, roadmap check, and the affected packages'
  tests green per task; full `make check` by the coordinator on merge.

## Tasks
[M57-consuming-receivers.tasks.yaml](M57-consuming-receivers.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | GBC borrow conversions `ref[T](r)`, `mut[T](r)` (types, IR, codegen); GBC-syntax run and fail fixtures; gbc-syntax.md | — |
| T2 | Translator: named slice conversions that only lend become borrow conversions; `sort.Sort(byAge(people))` run fixture; limitations | T1 |
| T3 | `//gbc:recv own`: directive, pin, moving calls, interface hint; Go run, fail and translate/fail fixtures; convert `recv_move`, `cleanup_paths`; directives.md | — |
| T4 | Owning method values inferred from escape; `go v.M()` of value receivers; Copy-sharing check; fixtures; convert `conc_scoped` if possible; docs sweep | T3 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
