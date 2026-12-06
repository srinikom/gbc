---
id: M63-shared-waitgroup
title: A counting WaitGroup shared through arc
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 59
summary: Accept a sync.WaitGroup stored in a struct or passed by pointer (errgroup, singleflight) as a counting WaitGroup shared through arc whose goroutines may not borrow
---

# M63: A counting WaitGroup shared through arc

Queued 2026-12-05. **Decided by the human (2026-12-05):** option (b) of
design 0043 decision 7 (progress/M61-translator-corpus-gaps.md Blockers):
a counting WaitGroup type whose goroutines may not borrow, shared through
`arc`. Planned and approved 2026-12-05 under the human's delegation
(design [0060](../../docs/design/0060-shared-waitgroup.md), tasks below).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation; the human chose the counting WaitGroup).
- **Shipped (0060):** `sync.CountingWaitGroup` (Add/Done/Wait, `defer wg.Done()`, Go's negative-counter panic) in checker, IR, codegen and runtime (T1); the translator turns WaitGroups that are struct fields, pointer parameters or package-level into counting WaitGroups shared through arc, goroutines on them may not borrow (T2); corpus re-run (T3).
- **Results:** no corpus package blocked by WaitGroups: x/sync/errgroup and the semaphore tests moved on to translator errors.
- **Surprises:** a type-checker crash on oklog/ulid's command surfaced in the corpus run (fixed by M89 T2).
- **Follow-ups:** errgroup's `Go(f func() error)` (a goroutine capturing a borrowed function value); embedded WaitGroups; Go's misuse panics other than the negative counter; `//gbc:clone` ignored on a mutex-guarded field return (fixed by M89 T5).
- Commits: `git log --grep '^M63'`.

## Goal
A `sync.WaitGroup` stored in a struct field, passed by pointer or
declared at package level and shared with goroutines
(`errgroup.Group.wg`, singleflight's `call.wg`, worker pools,
`go worker(i, &wg)`) is rejected today: the goroutines it waits for are
not scoped by any local, so their borrows cannot be bounded. Such
WaitGroups become a counting kind, `sync.CountingWaitGroup`, whose
`Add`/`Done`/`Wait` work through any shared access (a field, an `arc`
handle, a global), and the goroutines it counts are ordinary `go`
statements, which already may not borrow. The local, scoped `wg.Go`
form (0010, M61 T7) is unchanged.

## Design
[0060-shared-waitgroup](../../docs/design/0060-shared-waitgroup.md)
(`Status: accepted`, delegated). In short: a new Sync, non-Copy,
non-cloneable builtin type with Go's counter semantics (negative counter
panics, many waiters, reuse after `Wait`), implemented by one atomic
word and a waiter list in the runtime; the translator maps package-level
and field WaitGroups to it, `*sync.WaitGroup` to
`arc[sync.CountingWaitGroup]`, and shares structs that hold one as
`arc[T]` (no lock); `go p.M(args)` on such a handle becomes a goroutine
literal owning a clone of the handle.

## Decided (2026-12-05, delegated)
- **The type.** A new GBC type `sync.CountingWaitGroup` (0060 decision 1),
  not a second mode of `sync.WaitGroup` chosen by position: the two have
  different ownership rules (scoped loans vs none), and diagnostics and
  `-emit-gbc` output must say which one a program uses.
- **How the enclosing struct becomes shared.** A struct type with a
  `sync.WaitGroup` field is shared through `arc[T]` without a lock
  (decision 5), inferred from the type declaration (no directive): its
  pointers become handles and its fields are read-only through them; a
  field goroutines change needs Go's synchronization made explicit
  (`//gbc:guards` mutex, atomic, channel). `//gbc:shared sync`'s
  `arc[mutex[T]]` is not used: `Wait` under the lock would deadlock
  with the goroutines' `Done`.
- **Diagnostics.** The counted goroutines' borrows are rejected by the
  existing `go` statement rules (0010) with their existing messages;
  new messages: `CountingWaitGroup` method set, clone, directive conflict,
  embedded WaitGroup, negative counter panic (Go's text).
- **Corpus target.** `golang.org/x/sync/errgroup` (blocked:waitgroup)
  and the tests of `x/sync/semaphore`: expected to move to their next
  blocker (`sync.Once`, a func field, `g.err` written by goroutines);
  re-run the corpus and record where they move.

## Constraints
Never weaken a rejection: a goroutine that borrows stays rejected (fail
fixtures in `testdata/fail/adversarial.go`); compile-pass and
compile-fail fixtures; `make tsan` and `make sanitize` green on every
concurrency fixture added. The scoped WaitGroup's behaviour and the
M61 `wg.Go` rewrite do not change. M90 (goroutines held until `main`)
changes `gbc_go` in the runtime in parallel: keep the counting
WaitGroup's runtime code separate from goroutine start/exit.

## Out of scope
`wg.Go(f)` on a counting WaitGroup; value-typed locals of arc-shared
types (`var g errgroup.Group`, still "allocate it with &T{...}");
`sync.Once` fields; detecting Go's WaitGroup misuse panics; embedded
WaitGroups.

## Acceptance (milestone)
- GBC-syntax run fixtures (Add/Done/Wait in a field behind `arc`, a
  global, many waiters, reuse after `Wait`, negative counter panic with
  Go's message and exit status) and fail fixtures (borrowing goroutines
  counted by a counting WaitGroup, clone, method set, scoped WaitGroup
  still without Add/Done); adversarial entries.
- Go-syntax run fixtures (gocompat, output equals `go run`): worker pool
  with `*sync.WaitGroup` parameters, a package-level WaitGroup, a pool
  struct with a WaitGroup field and `go p.worker()`, an errgroup-like
  group (mutex-guarded first error), a singleflight-like call struct
  waited on by several goroutines; translate fail fixtures for the
  rejected shapes.
- `make sanitize` and `make tsan` green on them; scheduler tests.
- Corpus re-run with `docs/ecosystem.md` and `ecosystem/manifest.txt`
  updated if blockers move; 0060 `Status: implemented`; 0010, 0016,
  0043 amended; docs/limitations.md, docs/gbc_vs_go.md, docs/testing.md,
  docs/gbc-syntax.md updated.

## Tasks
[M63-shared-waitgroup.tasks.yaml](M63-shared-waitgroup.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `sync.CountingWaitGroup`: checker, IR, codegen, runtime (0060 decisions 1-3); GBC-syntax run and fail fixtures; sanitize, tsan | — |
| T2 | Translator: package-level, field and pointer WaitGroups; structs holding one shared through `arc[T]`; `go p.M(args)` on a handle (decisions 4-6); gocompat run and translate fail fixtures | T1 |
| T3 | Corpus re-run; docs (0010, 0016, 0043 amended, 0060 implemented, limitations, gbc_vs_go, gbc-syntax, testing, ecosystem) | T2 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
