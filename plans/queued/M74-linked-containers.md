---
id: M74-linked-containers
title: container/list and container/ring
status: queued
priority: 66
summary: Doubly linked list and ring with an ownership-compatible representation and Go's API
---

# M74: container/list and container/ring

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Not planned or approved yet.

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 2

## Goal
`container/list` and `container/ring` are doubly linked: every element
points to its neighbours and its list (25 borrowing-struct
diagnostics). Ownership forbids the cycles directly. Provide Go's API
over a representation GBC accepts: an index arena owned by the list
(elements are handles), or `rc` with weak back-links.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `container/list` | 235 | 28 | borrowing-struct 25, translate 3 |
| `container/ring` | 136 | 2 | translate 2 |
| **total** | 371 | 30 | |

## Decided by the human (2026-12-06, soundness)
- **Representation:** the List (and Ring) owns its nodes in an arena;
  `*Element` becomes a handle (index plus generation counter, plus the
  owning list's identity). Using a handle after its element was removed,
  or with another list, is a run-time panic, never memory unsafety. No
  rc/weak; no runtime changes needed.
- Go's "`e.Next()` after `Remove(e)` returns nil" behaviour should be
  kept if the handle design allows it; otherwise record the divergence.

## Open questions (planning)
- Representation: arena of nodes with `*Element` as an index handle (stale handles detected at run time), or rc/weak (needs weak references in the runtime)?
- `Element.Value any` and moving values in and out; iteration while mutating (`e.Next()` after `Remove(e)` is valid in Go).
- Needs a design doc: the first library type whose Go pointers become handles.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
