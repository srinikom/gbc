---
id: M58-borrowed-func-types
title: Directives on function types (borrowed parameters and results, thread safety)
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 5
summary: Go code can state, with directives on a function type, parameter or interface method, that it takes or returns borrows (func(ref[T]), iterators yielding references, closures returning borrows) and that it is thread-safe (callable from wg.Go and goroutines), so callbacks over borrowed elements, maps iterators, sort callbacks and parallel loops taking a callback can be written in Go
---

# M58: Directives on function types

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`). M43 (thread-safe func types) is merged here.

Queued 2026-12-04 (human, reviewing the M53 findings). Planned and approved
2026-12-05 under the human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** thread-safe function values `func(sync, ...)` (T1); func specs `//gbc:param f=func(mut)` giving callback parameters borrowed modes (T2); `//gbc:param f=sync` and inference for wg.Go-captured parameters (T3); borrowed results `func(ref)ref` (T4); thread-safe borrowed interfaces `ref[I, sync]` (T5); sort.Slice and slices.SortFunc families in Go (T6); iterators yielding borrows and the slices iterators in Go (T7, by plan change). Design 0048. M43 merged in.
- **Results:** run fixtures matching `go run`, tsan and sanitize on the concurrency fixtures; full test suite green on the merge at 2606e1d.
- **Surprises:** the T3/T5 inference restores M44's rejected pattern (wg.Go goroutines reading interface or callback parameters) by moving the check to callers; three fail fixtures were rewritten accordingly, reviewed by the coordinator, no rejection dropped. `&*r` could have made a borrowed interface look owned; a guard was added.
- **Follow-ups:** maps stays GBC (value borrows Go cannot address; Equal compares in place); copyable slices variants, collectRef/sortedRef; nested function types in specs; named function types; `ref[I, sync]` with a named lifetime; path/filepath.WalkDir could use a func spec.
- Commits: `git log --grep '^M58-borrowed-func-types'`.

## Background
No directive gives a `func` type borrowed parameters or results. GBC
writes `func(ref[T])`, iterators yielding `ref[V]`, and closures or
interface methods returning references; Go input cannot. This keeps
callbacks over borrowed elements and closures returning borrows in GBC
syntax (M53 T6), and is why `maps` (iterators lending `ref[V]`) stays
GBC and why `slices`/`sort` callbacks taking `ref[T]` stay in
gbc-tagged files (M53 T3, T4 plan changes). A result borrowing a
variadic parameter is the same gap.

Merged from M43 (plans/dropped/M43-thread-safe-func-types.md): a
`func` value says nothing about its captures, so a `wg.Go` literal may
call only a `func` whose environment is known at that point; a `func`
parameter is rejected ("the goroutine cannot call f (type func() int):
its captures are not known here"). That rules out worker pools and
parallel loops taking a callback, which Rust allows with `F: Fn(usize)
+ Sync`:

```go
func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}
```

M44 (0051) made borrowed interfaces neither Send nor Sync and proposed
that this plan's marker also cover interface parameters (`&(dyn Tr +
Sync)`).

## Goal
A directive on a parameter of function type (functions, methods,
interface methods) states which of the function type's parameters and
results borrow and whether it is thread-safe; function literals and
named functions passed to it lower accordingly; a thread-safe callback
may be called from `wg.Go` goroutines; thread-safe borrowed interface
parameters exist; the gbc-tagged callback functions of `slices`/`sort`
and `maps`' iterators move to Go where the directives express them.

## Design
[0048-func-type-directives](../../docs/design/0048-func-type-directives.md)
(`Status: accepted`, delegated).

## Decided (2026-12-05, delegated)
- **Syntax** (open question 1): one grammar, a *func spec*
  `func(M,...)R+sync` or `sync`, written as the mode of a parameter in
  the existing `//gbc:param f=SPEC` (functions, methods, interface
  methods). Not on named function types: they do not lower in GBC at all
  today; a `//gbc:func SPEC` on the type spec is reserved for when they
  do (0048 decisions 1, 6).
- **Unnamed function types / iterators** (question 2): unnamed function
  types in parameter lists take the spec; iterator results yielding
  borrows use the existing `//gbc:result borrows(x)` on an
  `iter.Seq[*V]`/`iter.Seq2[K, *V]` result; nested positions (`func(yield
  func(*V) bool)` parameters) are out of scope (decision 6).
- **Interface methods returning references** (question 3): a spec on an
  interface method's function-typed parameter is taken by every
  implementation (as `//gbc:param` pins there, M49).
- **Sync only or Send and Sync** (M43): Sync only (shared-callable and
  Sync captures, Rust's `Fn + Sync`); no Send-only variant (decision 3f).
- **GBC form**: `func(sync, P...) R`, a leading marker as an interface's
  `M(mut, ...)`; borrowing only.
- **Conversions** (M43): thread-safe to plain implicitly; plain to
  thread-safe only from a function literal, a named function, a local
  bound once to either, a `ref`-receiver method value of a thread-safe
  receiver, or a thread-safe value — never from an opaque value
  (decision 3d).
- **Owning closures** (M43): not thread-safe in this milestone
  (`*func(sync, ...)` rejected; `*func` does not convert) (decision 3e).
- **Inference** (M43): the translator infers the marker for a
  function-typed (or interface-typed) parameter that a `wg.Go` literal in
  the body captures, except for functions used as values and interface
  methods; sound because every caller's argument is checked (decision 4).
- **Nesting** (M43): thread-safe values are reference types, never
  fields or elements, so `wg.Go`'s check needs no deep walk (3g).
- **Generics** (M43): as function types; instances re-checked (3h).
- **Thread-safe borrowed interfaces** (M44's proposal): accepted as
  `ref[I, sync]`, lent only from a Sync value, an owned interface or
  another thread-safe reference; `ref[I]`/`mut[I]` never convert to it
  (decision 5).
- **M40's copying adapter**: unnecessary for named functions whose value
  uses all flow to parameters with the same spec (they take the spec's
  modes); kept for `ref` positions otherwise; rejected for `mut`
  positions (copies would lose writes) (decision 2).
- **M57's owning method values**: unaffected; owning closures are not
  thread-safe yet. A borrowing `ref`-receiver method value of a
  thread-safe receiver converts (decision 3d).

## Constraints
- Soundness first: no rejection weakened; every new acceptance has its
  unsafe neighbour in a fail fixture (`testdata/fail/adversarial.go` or
  `testdata/gbcsyntax/fail/adversarial_gbc.go` for would-be races and
  dangling borrows). Concurrency fixtures under `make tsan`.
- Translator output deterministic; diagnostics in Go words.
- Concurrent agents (M61, M41, M59, M56, M60): focused edits, no
  reformatting of shared files.

## Out of scope
Named function types; thread-safe owning closures and a Send-only
variant; specs for nested function positions, function-typed results
and fields; `mut[I]` thread-safe variants and explicit lifetimes with
`sync`.

## Acceptance (milestone)
- GBC: `func(sync, ...)` accepted where 0048 allows it and rejected
  everywhere else, with adversarial fail fixtures and a tsan run.
- Go: `//gbc:param f=func(...)` lowers borrowed callback parameters and
  results; the forEach / maxBy examples of 0048 translate and print what
  Go prints; a callback retaining the borrow is rejected.
- Go: the parallel worker example translates (marker inferred or
  written) and runs under tsan; the unsafe callers are rejected.
- `ref[I, sync]` and `//gbc:param w=sync` on interface parameters, with
  fail fixtures for every laundering path.
- `sort`/`slices` callback functions and iterators in Go where the
  directives express them (the rest listed with reasons).
- docs: 0048 implementation notes, 0004/0010/0032/0051 pointers,
  directives.md, gbc-syntax.md, limitations.md, testing.md.
- gofmt, `go vet ./...`, roadmap check, affected packages' tests per
  task; full `make check` by the coordinator on merge.

## Tasks
[M58-borrowed-func-types.tasks.yaml](M58-borrowed-func-types.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | GBC thread-safe function values `func(sync, ...)`: types, conversions, shared calls, `wg.Go`; gbcsyntax run and adversarial fail fixtures; tsan | — |
| T2 | Translator: func specs in `//gbc:param` (borrowed parameters), callee calls, literal and named-function callers, interface methods, suggestion; Go fixtures | — |
| T3 | Translator: `sync` specs and inference for `wg.Go`-captured function parameters; worker-pool run and fail fixtures; tsan | T1, T2 |
| T4 | Translator: borrowed results in func specs (closures returning borrows) | T2 |
| T5 | Thread-safe borrowed interfaces `ref[I, sync]` (checker) and `//gbc:param w=sync` / inference (translator); fail fixtures | T1, T3 |
| T6 | Standard library: `sort`/`slices` callback functions and `maps`/`slices` iterators in Go with the directives (`//gbc:result borrows` on iterator results) | T2, T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | T6's iterator part (iterators yielding borrows, slices iterators and maps in Go) split into a new T7 (progress request of 2026-12-05) | the human's delegation of 2026-12-05 (coordinator) |
