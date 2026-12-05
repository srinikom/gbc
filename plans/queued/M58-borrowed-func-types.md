---
id: M58-borrowed-func-types
title: Directives on function types (borrowed parameters and results, thread safety)
status: queued
priority: 5
summary: Go code can state, with directives on a function type, parameter or interface method, that it takes or returns borrows (func(ref[T]), iterators yielding references, closures returning borrows) and that it is thread-safe (callable from wg.Go and goroutines), so callbacks over borrowed elements, maps iterators, sort callbacks and parallel loops taking a callback can be written in Go
---

# M58: Borrowed function types in Go source (idea)

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`). M43 (thread-safe func types) is merged here.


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

## Merged from M43: thread-safe function types (2026-12-05)
A `func` value says nothing about its captures, so a `wg.Go` literal may
call only a `func` whose environment is known at that point; a `func`
parameter is rejected ("the goroutine cannot call f (type func() int):
its captures are not known here"). That rules out worker pools and
parallel loops taking a callback, which Rust allows with `F: Fn(usize) +
Sync`:

```go
func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}
```

Goal (added): a directive marks a function type or parameter
thread-safe; converting a closure to it checks its captures (Sync for
shared, Send for exclusive) and that it is shared-callable (0032);
marked values may be captured by `wg.Go` literals; named functions
convert freely. Questions carried over from M43 (plans/dropped/M43):
Sync only or Send and Sync variants; conversions (marked to unmarked
implicitly; unmarked to marked only from a literal or a known local);
owning closures; inference of the marker for Go `func` parameters that
reach `wg.Go` or `go`; nesting once func values may be fields; generics.
One directive syntax for both halves of this plan.
