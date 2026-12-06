---
id: M86-set-once-globals
title: Checked one-time initialization of package-level variables
status: queued
priority: 55
summary: Accept package-level variables written only during one-time initialization (init, sync.Once/OnceValue, main before the first go statement) and read only after it, like Rust's OnceLock; plain writes stay rejected
---

# M86: Checked one-time initialization of package-level variables

Queued 2026-12-05. **Decided by the human (2026-12-05):** package-level
variables written after initialization stay rejected, as in safe Rust
(design 0043 decision 3, option (a), progress/M61-translator-corpus-gaps.md);
and a checked one-time initialization, Rust's `OnceLock`, is queued.
Not planned yet.

## Goal
Go builds many package-level tables lazily or once: `hash/crc32`'s
`castagnoliTable` under a `sync.Once`, `html`'s entity map,
`crypto.RegisterHash`, `gob.Register`, `image.RegisterFormat`,
`flag.BoolVar(&global, ...)` in `main`, test setup assigning globals.
Accept a write to a package-level variable when it is provably part of
one-time initialization:
- inside `init()` (Go runs all `init`s before `main`, single-threaded);
- inside the function given to a `sync.Once.Do`, `sync.OnceFunc`,
  `OnceValue` or `OnceValues` (the Once's completion happens-before
  every return from `Do`);
- in `main` (or a function only `main` calls) before the program's first
  `go` statement;
and every read of such a variable must come after that initialization:
after `init` (any code outside `init`), or dominated by the call of the
same Once's `Do` (or the OnceValue function), or after the
single-threaded prefix of `main`. A write anywhere else, or a read that
could run concurrently with the write, stays rejected with a message
that names the rule.

## Open questions (planning)
- Analysis precision: dominance of `once.Do(f)` over reads across
  functions (a helper that calls `Do` then reads); calls through
  function values; the "before the first go statement" prefix of `main`
  across calls.
- Values: may a once-initialized global hold owned heap data (maps,
  slices) that is then lent `ref` to readers for the rest of the
  program? (It is never freed before exit, as other globals.)
- Interaction with M56's atomic globals and M60's `//gbc:guards`, and
  with goroutines started from `init` (Go allows it: then `init` is
  not single-threaded).
- Corpus and stdlib targets: which packages move (survey method of the
  M67-M85 plans).

## Constraints
Never weaken a rejection: anything the analysis cannot prove stays
rejected; adversarial fixtures for each race (a read before `Do`, a
write in a goroutine started from `init`, a second `Do` on another
Once, a write after `main`'s first `go`); `make tsan` on the run
fixtures.
