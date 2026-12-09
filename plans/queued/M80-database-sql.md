---
id: M80-database-sql
title: database/sql
status: queued
priority: 66
summary: database/sql and database/sql/driver: connection pool, Rows scanning into any
---

# M80: database/sql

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
`database/sql` (4 400 lines, 35 diagnostics) keeps a pool of
connections shared by goroutines and scans rows into `any` destinations
through `reflect` (`Rows.Scan(&a, &b)`).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `database/sql` | 4420 | 35 | translate 32, reflect 3 |
| `database/sql/driver` | 855 | 1 | reflect 1 |
| **total** | 5275 | 36 | |

## Depends on
- M64-reflect-setters (Scan, driver.Value conversion)
- M63-shared-waitgroup or arc-shared pool state

## Open questions (planning)
- Pool and `*sql.DB` shared across goroutines: arc + mutex-guarded fields (`//gbc:guards`, M60)?
- A driver to test against: a pure-Go in-memory driver in the test suite (no cgo sqlite).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
