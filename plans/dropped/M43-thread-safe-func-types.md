---
id: M43-thread-safe-func-types
title: Thread-safe func types
status: dropped
priority: 43
summary: A func type that only accepts closures whose captures are safe to share between goroutines (Rust's F: Fn + Sync), so func parameters can be called from wg.Go
---

# M43: Thread-safe func types (draft)

Dropped 2026-12-05 (planning session, human): merged into [M58](../queued/M58-borrowed-func-types.md), "Directives on function types": in Go source both the borrowed parameters and the thread-safety marker are directives on a function type. The background and questions below carry over; the syntax question becomes a directive question.


Queued on 2026-11-21, from the review of a data race found during M37 T4
(option B; option A shipped as a maintenance fix, see
progress/maintenance.md, 2026-11-21).

## Background
A `func` type says nothing about what the closure captures. Since the
2026-11-21 fix, a `wg.Go` literal may call a `func` value only when its
environment is known at that point: a local bound once to a function
literal (captures checked) or to a named function. A `func` parameter is
rejected ("the goroutine cannot call f (type func() int): its captures
are not known here"), which matches Rust's default (`dyn Fn` is not
`Send`/`Sync`) but leaves no way to write

```go
func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}
```

which Rust allows with `F: Fn(usize) + Sync`. Go programs in this shape
(worker pools, parallel loops taking a callback) are likely in M40/M41
corpora and in translated code.

## Goal
A way to mark a `func` type as thread-safe: converting a closure to it
checks, at the conversion, that its captures are safe to share (Sync
for shared captures; Send for exclusive ones) and that it is
shared-callable when it will be called concurrently; values of the
marked type may be captured by `wg.Go` literals. Named functions convert
freely.

## Open questions (resolve before activating)
- Syntax: a new type form (`sync func(...)`, `func(...) sync`), a
  wrapper (`syncfn[func(...)]`), or a constraint-like marker. Must read
  well in signatures and in translated Go.
- Which guarantees the marker carries: Sync only (called concurrently by
  shared borrow, so the closure must also be shared-callable, 0032), or
  separate Send (moved to one goroutine) and Sync variants, as in Rust.
- Conversions: marked to unmarked implicitly; unmarked to marked only
  from a literal or a known local (the T4 analysis), never from an
  opaque value.
- Owning closures (`*func`): whether the marker applies to them too
  (their captures are already Send at creation; Sync is not checked).
- Translator: when to emit the marked type for a Go `func` parameter
  (parameters that reach `wg.Go` or `go`, found by whole-program
  analysis like other modes) and how to report the failures.
- Nesting: `func` values cannot be fields, elements or behind references
  today; if a later milestone allows that, the wg.Go check must look
  inside captured values (the 2026-11-21 fix only checks variables).
- Generic code: interaction with type parameters constrained by func
  types (0023).

Tasks are written when this plan is activated, not before.
