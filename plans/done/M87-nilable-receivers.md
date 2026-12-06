---
id: M87-nilable-receivers
title: Methods on nil pointers (nil-able receivers)
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 58
summary: A method whose body tests its receiver against nil gets a nil-able receiver (ref[T, nil]), so Go code that calls methods on nil pointers keeps its behaviour; every use through it must be dominated by the nil test (checked)
---

# M87: Methods on nil pointers (nil-able receivers)

Queued 2026-12-05. **Decided by the human (2026-12-05):** nil receivers
(design 0043 decision 4, progress/M61-translator-corpus-gaps.md
Blockers) get a nil-able receiver form; until it ships, such code stays
rejected. Planned and approved 2026-12-05 under the human's delegation
(design [0058](../../docs/design/0058-nilable-receivers.md), tasks
below).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation; the human chose the nil-able receiver form).
- **Shipped (0058, 0016/0043 amendments):** `ref[T, nil]` / `mut[T, nil]` on receivers, parameters and locals of struct type; a nil test must dominate every use (narrowing after `if r == nil { return }`, `!= nil`, `||`, `for t != nil`; invalidated by assignment, mutable borrow, move); generated code keeps Go's nil-dereference panic (T1); the translator infers nil-able receivers and parameters compared with nil, callers pass `&x`, references, nil or boxes; M37/M61's pinned nil-able parameter bug fixed (T2); corpus and stdlib survey (T3).
- **Results:** fatih/color moved blocked:translate -> blocked:unsafe (its own code translates); shlex/semver/mapstructure receiver errors gone; 72 stdlib methods compare their receiver with nil, the surveyed shapes translate.
- **Surprises:** found and fixed a codegen bug: borrowing method values of one method shared one closure environment (`f := a.Get; g := b.Get` called b twice).
- **Follow-ups:** interfaces holding a nil *T (method calls panic where Go runs them); getters returning pointer fields (reference results); the type cannot be written on function-literal parameters or func types.
- Commits: `git log --grep '^M87'`.

## Goal
Go runs a method called on a nil pointer, and code relies on it:
`func (c *Config) Get() string { if c == nil { return "default" } ...}`
(fatih/color, shlex, semver, mapstructure, test helpers: 10 corpus
errors in 7 packages; ~28 stdlib sites in the 2026-12-05 survey, e.g.
`go/ast`, `crypto/cipher`, `net/http`). GBC borrows the receiver, so
the call panics and the comparison is rejected. Translate such methods
with a receiver that may be nil (an optional borrow), let callers pass
a nil pointer, and require the method to test it before any field
access or method call through it (Go's nil dereference panic is kept
where Go would panic).

## Design
[0058-nilable-receivers](../../docs/design/0058-nilable-receivers.md)
(`Status: accepted`, delegated). In short: a nil-able reference type
`ref[T, nil]`/`mut[T, nil]` (Rust's `Option<&T>`), allowed only for
receivers, parameters and locals; a compile-time must-analysis on the IR
requires a dominating nil test before every use through it (plus Go's
run-time nil check in codegen as defence in depth); the translator
infers it for pointer receivers compared with nil and for M37's
nil-able parameters (replacing `ref[*T]`, which fixes the pinned
`&local`/`nil` argument bug).

## Decided (2026-12-05, delegated)
- **Receiver form.** A nil-able reference type `ref[T, nil]` /
  `mut[T, nil]` (0058 decision 1), spelled like `ref[I, sync]`, rather
  than reusing `ref[*T]` (a borrow of a box *variable*: a caller holding
  `&local`, a `ref[T]` or `nil` has none, the M61 bug). Narrowing is a
  forward must-analysis on the IR in `internal/borrow` (decision 3):
  the test's edges, `||`/`&&` short circuits and early returns narrow;
  assignments, exclusive borrows and moves of the reference kill;
  copies propagate forward only; closures capturing it by shared borrow
  inherit the creation point's facts.
- **Which methods.** Inferred: a pointer receiver compared with nil in
  its method's body (0058 decision 2). No directive (GBC syntax writes
  the type when needed).
- **Interface satisfaction and method values.** A nil-able method is a
  `ref`/`mut` method for interfaces and method values; a borrowing
  method value of a nil box captures the nil receiver. An interface
  holding a nil `*T` is out of scope (0058 decision 5): GBC converts a
  nil box to a nil interface today; Go's behaviour needs interface
  values with a null data pointer, which every interface operation
  would have to handle (assertions lend `ref[T]`), a separate
  soundness-sensitive change listed for a later plan.
- **The pinned bug.** In scope: M37's nil-compared parameters become
  `ref[T, nil]`/`mut[T, nil]` (0058 decision 4); callers pass `&x`,
  references, `nil` or boxes. testdata/translate/fail/nilarg.go's case
  becomes a run fixture.
- **Soundness choice.** Static dominance is required (the plan's
  stricter option), with codegen's nil check kept as defence in depth;
  no rule accepts an unchecked use.

## Constraints
Sound: no field access through a possibly-nil receiver without a test
(or a run-time check that panics as Go does); fail fixtures for each
(access before the test, test of a copy then use of the original,
assignment to the receiver after the test, closures and goroutines
capturing it, printing it, passing it to a `ref[T]` parameter); never
weaken a rejection. Translator changes in new files where possible
(M90 works in the translator's registry recognition, M64 in reflect).

## Out of scope
Interfaces holding a nil `*T` (0058 decision 5); nil-able locals for
traversals, nil-able results and fields (the translator does not infer
them); owning method values (`&p.M`) of nil-able methods.

## Acceptance (milestone)
- GBC syntax: run and fail fixtures for `ref[T, nil]`/`mut[T, nil]`
  (conversions, comparisons, narrowing shapes; every rejected shape of
  0058's examples) under testdata/gbcsyntax.
- Go input: run fixtures (gocompat, output equals `go run`, leak check)
  for fatih/color-, semver-, shlex- and mapstructure-like shapes, nil
  `*T` fields walked by nil-able methods, method values of a nil box,
  `&local`/`nil` passed to nil-compared parameters; adversarial fail
  fixtures; `make sanitize` on the run fixtures.
- Corpus re-run with `docs/ecosystem.md` and `ecosystem/manifest.txt`
  updated; a brief stdlib survey (go/ast, crypto/cipher shapes).
- 0058 `Status: implemented`; 0016 and 0043 amended; docs/gbc-syntax.md,
  docs/limitations.md, docs/gbc_vs_go.md, docs/testing.md updated.

## Tasks
[M87-nilable-receivers.tasks.yaml](M87-nilable-receivers.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | GBC language: `ref[T, nil]`/`mut[T, nil]` in types (spelling, placement, conversions, comparisons, receivers), IR (conversions, nil-passing receiver borrows, method values), codegen; the nil-test analysis (borrow/nilable.go); GBC-syntax run and fail fixtures | — |
| T2 | Translator: nil-compared pointer receivers and parameters become nil-able; call sites; run (gocompat) and fail fixtures; translate goldens | T1 |
| T3 | Corpus re-run, stdlib survey, docs (0058 implemented, 0016, 0043, gbc-syntax, limitations, gbc_vs_go, testing, ecosystem) | T2 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
