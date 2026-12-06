---
id: M78-go-types
title: go/types
status: queued
priority: 76
summary: Go's type checker: a large cyclic object graph (24 000 lines, 336 first-gate diagnostics)
---

# M78: go/types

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

**Tier:** 2 (hard)

## Goal
`go/types` is the hardest package surveyed: objects, scopes and types
form a cyclic graph (a type's methods point back to the type, scopes to
parents), and 248 of its 336 diagnostics are borrowing structs. Plan
only after M68 and M77, and decide whether a faithful port is feasible
(arena of objects with handle types) or the package stays out of scope.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `go/types` | 24021 | 336 | borrowing-struct 248, translate 73, global-mutation 15 |
| **total** | 24021 | 336 | |

## Depends on
- M77-go-syntax-packages
- M68-owning-struct-fields
- M73-math-big (constant evaluation)

## Open questions (planning)
- Feasibility study first: port a slice (Universe, basic types, scopes) over an arena and measure the API distortion.
- Drop it (Tier 4) if handles change too much of the API real tools use.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
