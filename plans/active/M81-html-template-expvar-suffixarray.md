---
id: M81-html-template-expvar-suffixarray
title: html/template, expvar and index/suffixarray
status: queued
priority: 72
summary: html/template over M42's text/template, expvar, index/suffixarray
---

# M81: html/template, expvar and index/suffixarray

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
`html/template` is `text/template` plus a context-aware escaping pass
over the parse tree (reflect 3, global caches); GBC's `text/template`
(M42) has its own node store, so the escaper must be ported onto it.
`expvar` needs missing `runtime`/`strconv` members and a global
registry; `index/suffixarray` has borrowing structs in its SA-IS
construction.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `html/template` | 4848 | 5 | reflect 3, global-mutation 1, translate 1 |
| `expvar` | 417 | 16 | translate 6, pkg-member:runtime 2, pkg-member:slices 2, pkg-member:strconv 2 |
| `index/suffixarray` | 3010 | 13 | borrowing-struct 7, translate 6 |
| **total** | 8275 | 34 | |

## Depends on
- M42's text/template (done)
- M68-owning-struct-fields

## Open questions (planning)
- Port the escaper to GBC's node store or switch text/template to Go's `text/template/parse` (M77)?

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
