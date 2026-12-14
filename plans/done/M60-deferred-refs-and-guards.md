---
id: M60-deferred-refs-and-guards
title: Reference variables declared before assignment, and guards held across statements, in Go source
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 9
summary: Go code can declare a reference or view variable before assigning it (var q *int; q = &x) and hold a mutex guard across a call to a "Locked" helper (//gbc:locked mu); the translator stops adding a second lock path or releasing a deferred Unlock early
---

# M60: Deferred references and held guards in Go source

Queued 2026-12-04 (human, reviewing the M53 findings). Planned and
approved 2026-12-05 under the human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** pointer and slice locals declared without a value become references or views when every assignment borrows (T1); five gbcsyntax cases moved to Go (T2); locks held as Go does: nested `defer Unlock` and re-locking calls in a lock region are errors, guard names hidden (T3); `//gbc:locked mu` helpers run on the caller's guard (T4); docs (T5). Design 0047.
- **Results:** adversarial fixtures for every soundness case (block-scoped referents, moved referents under deferred calls, captured helper calls, re-lock deadlocks); sanitize and tsan green on `locked_helpers` and `declrefs`; full test suite green on the merge at 1ba206a.
- **Surprises:** two run-time bugs became compile errors: the common "Locked" helper on an inferred mutex deadlocked, and `defer mu.Unlock()` in a nested block unlocked at block end. The merge needed a rebase by the implementing agent.
- **Follow-ups:** a `//gbc:locked` helper cannot return pointers into guarded data or be a method value; decision 6 does not follow function values or interfaces for mutex fields; borrowing structs declared without a value.
- Commits: `git log --grep '^M60-deferred-refs-and-guards'`.

## Background
`var q *int; q = &x` is rejected in Go input, since `*int` is an owning
pointer until a borrow is inferred at the declaration. The `mutex[T]`
and `cell` guard APIs held across statements (`g := m.Lock(); ...;
g.Unlock()` as values), `LockChecked`, `rwmutex` values shared by
`arc`, explicit `Borrow`/`BorrowMut` and `cell` without `rc` have no Go
form (M53 T6; docs/limitations.md). A borrowing struct inside another
struct, or declared without a value, is the same declaration-first gap.

Found while planning (2026-12-05): Go's "Locked" helper idiom (a method
that relies on its caller holding the mutex) is rejected with
`//gbc:guards` and **deadlocks** without it (the inferred mutex locks
again inside the helper; Go prints the result). `mu.Lock(); defer
mu.Unlock()` inside an `if` or a loop releases the lock at the end of
the block in GBC, while Go holds it until the function returns.

## Goal
A reference variable may be declared first and assigned later (every
path assigning a borrow), and Go code holds a guard across a call to a
helper through `//gbc:locked mu`; the translator never adds a lock Go
does not take while the same lock is held, nor releases a deferred
Unlock before Go does. The affected gbcsyntax fixtures are converted.

## Design
[0047-deferred-references-and-held-guards](../../docs/design/0047-deferred-references-and-held-guards.md)
(`Status: accepted`, delegated).

## Decided (2026-12-05, delegated)
- **Inference or `//gbc:ref`** (open question 1): inference from the
  assignments (0047 decision 1). A variable whose paths disagree (a
  borrow on one, an owned value on another) is an error naming both
  (decision 3); one that escapes, meets `nil` or is captured keeps Go's
  type and today's errors (decision 2). GBC's checker proves
  initialization on every path and the borrow's lifetime (decision 4).
- **Guards** (open question 2): M33 is the stack guard-page plan
  (runtime only) and unrelated; the Go lock-region mapping of 0016/0040
  is extended instead. A pointer into guarded data under `mu.Lock();
  defer mu.Unlock()` is already a borrow of the translator's guard, so
  it cannot outlive the lock; its errors are reworded so the guard
  variable's name never shows (decision 8). Holding a guard across a
  call is `//gbc:locked mu` on the helper (decision 5). The re-entry
  deadlock of inferred mutexes becomes a compile-time error (decision
  6), and `defer Unlock` outside the function's top-level block an
  error (decision 7).
- **The never-locked `//gbc:guards` mutex** (open question 3): fixed as
  maintenance (02a8ba8, `testdata/translate/guards_unlocked.go`);
  nothing left here.
- **GBC library guard APIs** (`mutex[T]` values, `LockChecked`, `cell`,
  `Borrow`/`BorrowMut`, `rwmutex` in `arc`): out of scope; their
  fixtures test GBC's library signatures and stay in
  `testdata/gbcsyntax` (decision 9).

## Constraints
- Never weaken a rejection: inference only turns a type error into a
  borrow GBC's checker validates; every new acceptance has fail
  fixtures for its unsafe neighbours, the would-be use-after-free ones
  in `testdata/fail/adversarial.go`.
- A rule that could accept a dangling reference or an unlocked access
  is not adopted: "decision needed (soundness)" in Progress.
- Diagnostics in user words (no `_g` names); deterministic output.
- Translator only (no checker, codegen or runtime change expected).

## Out of scope
GBC library guard APIs in Go input; borrowing structs declared without
a value or inside another struct; re-locking through explicit `Lock`
calls Go also makes (Go deadlocks too).

## Acceptance (milestone)
- `var q *T` / `var s []T` assigned borrows on every path translate to
  `ref`/`mut`/`view`/`mutview` and run as `go run` does; uninitialized
  paths, outliving borrows, deferred calls keeping a dead or moved
  referent, and mixed paths are rejected (fail and adversarial
  fixtures).
- `//gbc:locked mu` helpers translate and run (run fixture matching
  `go run`); calls outside a region, on another receiver, as values, in
  `go`/`defer`, re-locking inside the helper and writes under `RLock`
  are rejected.
- The inferred-mutex re-entry and the nested `defer Unlock` are
  compile-time errors; guard variables never appear in messages.
- The gbcsyntax fixtures whose only reason was a reference declared
  without a value are converted to Go.
- 0047, docs/directives.md, docs/limitations.md, docs/testing.md
  updated; gofmt, `go vet ./...`, roadmap check and the translate and
  driver fixture tests green per task; full `make check` by the
  coordinator on merge.

## Tasks
[M60-deferred-refs-and-guards.tasks.yaml](M60-deferred-refs-and-guards.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | References declared before assignment (0047 decisions 1-4): translator inference; translate, run and fail fixtures; adversarial cases | — |
| T2 | Convert the gbcsyntax fixtures whose reason was a reference declared without a value | T1 |
| T3 | Held-lock fixes: `defer Unlock` outside the top-level block (decision 7), inferred-mutex re-entry (decision 6), guard names out of messages (decision 8) | — |
| T4 | `//gbc:locked mu` helpers (decision 5): translate, run and fail fixtures | T3 |
| T5 | Docs: directives.md, limitations.md, testing.md, 0016/0040 cross-references | T1, T2, T3, T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
