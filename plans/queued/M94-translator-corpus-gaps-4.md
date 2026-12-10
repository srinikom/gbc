---
id: M94-translator-corpus-gaps-4
title: Translator corpus gaps 4
status: queued
priority: 62
summary: Bugs left by M91, M73, M74, M75 and M84, and the translate blockers M96 triages, starting with those that block the most corpus packages
---

# M94: Translator corpus gaps 4

Queued 2026-12-06 from M91's close-out. Not planned or approved yet.
Re-scoped 2026-12-09 (sequence agreed with the human: after M96): the
task list is built from M96's triage of the 24 `blocked:translate`
packages (uuid, pflag, gorilla/mux, httprouter, pkg/errors, difflib,
levenshtein, homedir, x/sync's errgroup, semaphore, singleflight and
syncmap, x/mod's module, sumdb, tlog, dirhash and storage, ...),
ordered by packages unblocked, plus the missing os/io/flag functions
the corpus reaches (`flag.Usage` for gosumcheck, ...). Shapes that need
a design (dirhash's borrowed pointers in a map, go-diff's view of a
slice it changes) get their own task with a design decision first.

## Goal
Unblock the corpus packages whose first blocker is a translator or
library gap (docs/ecosystem.md "M96 re-run": 23 packages, plus the 5
whose causes no other plan owns, folded in here 2026-12-09). Work in
the order of packages unblocked (M96 plan change request; repros in
progress/M96-corpus-triage.md "T2 findings"):

1. **`sync.Once`** and `sync.Map` (5: x/mod internal/lazyregexp,
   module, sumdb, x/sync/errgroup, x/sync/syncmap; later backoff), with
   lazyregexp's mutating method value `r.build` through a shared
   reference.
2. **Globals initialized from `*big.Int` methods** whose result borrows
   the receiver (2: go-humanize, go-humanize/english):
   `var BigKiByte = new(big.Int).Mul(...)`, maps of them.
3. **gorilla/mux:** the inferred `//gbc:result r` that the directive
   check then rejects (`route.go:149`); fix first, then re-measure mux
   (the M91 run saw 42 more errors behind it).
4. **x/sync/semaphore:** `s.waiters undefined` inside a `//gbc:locked`
   helper (the package is `needs-hints` since 1b6f9fe5).
5. **One package each, mechanical:** `flag.Usage`, `io.LimitReader`
   (gosumcheck); `nil` for a func parameter (ulid/cmd/ulid); a generic
   defined function type `OperationWithData[T]` (backoff); semver's
   pointer-parameter functions vs `cfunc`; the rest of M96's M94 rows.
6. **Go language gaps** (folded in from M96's "no plan" list, repros
   N1-N7): type aliases; `uintptr` and interfaces in constraint unions
   (lo/internal/constraints); `make([]T, n)` and copies of a `T` out of
   a slice for a type parameter (lo/parallel); a variable owned on one
   path and a re-slice on another (levenshtein; also lo/it, x/text);
   `errors.As` with an `interface{}` target (pkg/errors: changes
   errors.As[T], design first); `runtime.Caller`/`runtime.FuncForPC`
   (getopt, never a first error).
7. **Design first:** go-diff's view of a slice it changes; dirhash's
   borrowed pointers kept in a map.

Known bugs that no corpus package reaches first stay listed for later
(not tasks unless a task's re-measurement reaches them): M74's
`e.Value == nil` and owned `any` returns; M75's `&wg` printing, `x, ok
:= v.(T)` on a mutable interface reference, `&exec.Cmd{...}`,
`Header.Clone` of an empty header, newlines in header values; M84's
`errors.As` in larger expressions, `have[d.Name] = d`,
`strconv.QuotedPrefix`; a missing key's closure in a map of closures;
`//gbc:registry` for function values.

## Acceptance rule for every task
After a fix, re-run the corpus packages it targets and record each
one's **next** blocker (cause and owning plan) in Progress and
docs/ecosystem.md, so the triage stays current; a package counts as
unblocked only when it reaches `ok` or `needs-hints`.

## Constraints
- Never weaken a borrow-checker rejection; soundness choices go to the
  human. Run and fail fixtures for ownership fixes; corpus re-run.
