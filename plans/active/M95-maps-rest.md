---
id: M95-maps-rest
title: The rest of package maps
status: active
approved: 2026-12-08
approval: delegated by the human (2026-12-08: "let's go ahead and add coverage for rest of maps package")
priority: 60
summary: maps.Clone, Copy, Insert, DeleteFunc and EqualFunc for GBC and for Go programs
---

# M95: The rest of package maps

Queued and approved 2026-12-08 under the human's delegation (design
0071), on main bc8e580e.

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
