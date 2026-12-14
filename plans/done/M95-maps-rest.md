---
id: M95-maps-rest
title: The rest of package maps
status: done
approved: 2026-12-08
shipped: 2026-12-09
approval: delegated by the human (2026-12-08: "let's go ahead and add coverage for rest of maps package")
priority: 60
summary: maps.Clone, Copy, Insert, DeleteFunc and EqualFunc for GBC and for Go programs
---

# M95: The rest of package maps

Queued and approved 2026-12-08 under the human's delegation (design
0071), on main 5ed72b2e.

## Retrospective
Closed 2026-12-09 (close-out under the human's delegation).
- **Shipped:** every exported name of Go 1.26.2's `maps` (stdcov
  10 / 10). `maps.Clone` is the `clone` built-in; `Copy` and `insertRef`
  clone stored values; `Insert` moves pairs in; `DeleteFunc` and
  `EqualFunc` lend values to the callback, with copy variants for
  copyable values (T1, 7fdbe6d6). Go programs: callbacks over the new
  functions, `-explain` notes, differential tests against Go (T2,
  1eaa8761).
- **Decisions beyond the brief:** `clone` of a `cloneable`-constrained
  type parameter is allowed inside the standard library only, every
  type argument checked at the call; user generic code keeps 0039's
  rule (its open question stays open for the human). `-explain` lists
  Clone/Copy/Insert(All) over pointer, slice, map and interface values,
  not only pointers: Go shares a slice value's backing array too.
- **Surprises:** an inference bug bound `ref[V]` against a slice
  argument to the element type, so Go callbacks over slice values
  (`func(a, b []int) int` for `slices.SortFunc` too) failed to compile;
  fixed in T2. The blog's Part 1 and Part 4 now use `maps.Clone(s.hits)`
  unchanged.
- **Environment:** plain `make check` timed out at 30 minutes; it was
  the suite's size, not throttling as first recorded (idle machine,
  `internal/driver` 35m19s): fixed by `fix:` 07c14447 (60 minutes).
  Homebrew's binutils on PATH linked ASan binaries against Homebrew
  gcc's libstdc++, which needs a newer glibc (`TestLineASan`); the
  human unlinked binutils (2026-12-09) and the test passes with the
  normal PATH. The runs below used a PATH without `/home/linuxbrew`.
  T1 saw one `mutex_lockchecked/threads` failure under load (passes
  alone, -count=5); not seen since.
- **Verification at close-out (main 07c14447):** `make check`: gofmt,
  vet, roadmap check and 17 packages ok; `internal/driver` (2119 s) and
  `internal/gosrc` (89 s) ok with `-timeout 120m` and the clean PATH.
  `make sanitize` (every run fixture under ASan/UBSan) ok in 1225 s.
- Commits: `git log --grep '^M95'`.

## Goal
Provide the rest of Go's `maps` package: `Clone`, `Copy`, `Insert`,
`DeleteFunc` and `EqualFunc`, so Go programs that use them compile and
print what Go prints. M38 shipped `Keys`, `Values`, `All`, `Collect`
and `Equal`; 0014 pointed the rest at M41, which dropped `maps`, so the
rest was never planned.

## Decided (2026-12-08, delegated)
See docs/design/0071-maps-rest.md:
1. `maps.Clone(m)` is the `clone` built-in (as `slices.Clone`); values
   must be cloneable; nil stays nil; class 2 divergence on pointer
   values, listed by `-explain`.
2. `maps.Copy` clones each stored value; `Copy(m, m)` stays rejected.
3. `maps.Insert` moves yielded pairs in; an `insertRef` variant clones
   borrowed values.
4. `DeleteFunc`/`EqualFunc` lend values to the callback (`ref[V]`),
   pass copyable values by value (`xCopy` variants); DeleteFunc collects
   keys first, then deletes.
5. GBC-syntax library code in `stdlib/_src/maps/maps.go`.

No decision weakens a rejection; no soundness question is open.

## Constraints
- Standard library packages only; no runtime changes expected.
- Diagnostics in user-facing words; fail fixtures match them.

## Out of scope
- Borrowing-struct values in Clone/Copy (0071 unresolved).
- Changing `Equal`, `Keys`, `Values`, `All`, `Collect`.

## Acceptance (milestone)
- Every exported name of Go 1.26.2's `maps` is provided; the stdcov
  report shows `maps` complete.
- A differential test against Go covers all ten functions.
- docs/design/0014-stdlib.md lists the package as complete (and no
  longer points at M41); docs/limitations.md records the Clone/Copy
  divergence.
- Full `make check` and `make sanitize` green on the merge.

## Tasks
| ID | Summary | Deps |
|----|---------|------|
| T1 | Library: Clone (built-in), Copy, Insert/insertRef, DeleteFunc/deleteFuncCopy, EqualFunc/equalFuncCopy; checker variant selection; GBC-syntax run and fail fixtures | — |
| T2 | Go programs: translator callback modes, -explain divergence, differential test, gocompat and fail fixtures, docs, stdcov | T1 |

## Plan changes
| Date | Change | By |
|------|--------|----|
