---
id: M60-deferred-refs-and-guards
title: Reference variables declared before assignment, and guards held across statements, in Go source
status: queued
priority: 60
summary: Go code can declare a reference or view variable before assigning it (var q *int; q = &x) and hold a mutex or cell guard across statements, which Go input cannot express today
---

# M60: Deferred references and held guards in Go source (idea)

Queued 2026-12-04 (human, reviewing the M53 findings).

## Background
`var q *int; q = &x` is rejected in Go input, since `*int` is an owning
pointer until a borrow is inferred at the declaration. The `mutex[T]`
and `cell` guard APIs held across statements (`g := m.Lock(); ...;
g.Unlock()` as values), `LockChecked`, `rwmutex` values shared by
`arc`, explicit `Borrow`/`BorrowMut` and `cell` without `rc` have no Go
form (M53 T6; docs/limitations.md). A borrowing struct inside another
struct, or declared without a value, is the same declaration-first gap.

## Goal
A reference variable may be declared first and assigned later (one
assignment or every path assigning a borrow), and Go code holds a guard
across statements through `//gbc:guards` regions or a directive, with
the affected gbcsyntax fixtures converted.

## Open questions
- Inference of a reference type from later assignments versus a
  directive on the declaration (`//gbc:ref`), and the rule when paths
  disagree (owning on one, borrow on another).
- Guards: extend M33 (guard regions) or a new form; how Go's
  `mu.Lock(); defer mu.Unlock()` maps when the guarded value is used
  through a pointer.
- The `//gbc:guards` mutex that is never locked ("sync.Mutex is not
  supported") belongs here or to maintenance.
