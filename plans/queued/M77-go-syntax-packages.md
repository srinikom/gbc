---
id: M77-go-syntax-packages
title: go/token, scanner, ast, parser, printer and format
status: queued
priority: 69
summary: Go's syntax packages (and build/constraint, constant, doc, version, importer, text/template/parse) for tools written in Go
---

# M77: go/token, scanner, ast, parser, printer and format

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
Let tools that parse and print Go compile with GBC. `go/parser` (218
diagnostics) mostly hits `p *parser` passed to helpers where GBC has a
borrow (pointers outliving a borrow); `go/ast` nodes hold pointers to
each other and to comments (borrowing structs). `text/template/parse`
already exists in GBC as an index-based node store (M42 T8): the same
approach may suit `go/ast`.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `go/token` | 1458 | 3 | translate 3 |
| `go/scanner` | 1107 | 15 | translate 12, pkg:go/token 2, pkg:go/internal/scannerhooks 1 |
| `go/ast` | 3458 | 15 | borrowing-struct 10, translate 5 |
| `go/parser` | 3832 | 228 | translate 218, pkg:go/ast 3, pkg:go/token 3, pkg:go/build/constraint 1 |
| `go/printer` | 3757 | 17 | translate 10, borrowing-struct 7 |
| `go/format` | 309 | 20 | translate 12, pkg:go/ast 2, pkg:go/parser 2, pkg:go/printer 2 |
| `go/build` | 2591 | 15 | borrowing-struct 7, translate 5, global-mutation 3 |
| `go/build/constraint` | 693 | 23 | translate 23 |
| `go/constant` | 1441 | 4 | translate 3, global-mutation 1 |
| `go/doc` | 2716 | 2 | translate 2 |
| `go/doc/comment` | 2329 | 2 | borrowing-struct 1, translate 1 |
| `go/version` | 64 | 1 | pkg:internal/gover 1 |
| `go/importer` | 137 | 10 | translate 3, pkg-member:runtime 1, pkg:go/build 1, pkg:go/internal/gccgoimporter 1 |
| `text/template/parse` | 2547 | 5 | translate 5 |
| **total** | 26439 | 360 | |

## Depends on
- M68-owning-struct-fields
- M67-internal-std-packages (go/internal/*, internal/gover)
- M73-math-big (go/constant)

## Open questions (planning)
- `go/ast` as Go's pointer tree (each node owns its children; parents and `ast.Object` links dropped or indexed) — what breaks for real tools (gofmt, linters)?
- `*token.FileSet` shared by every node position: arc or a global table?
- `go/build` and `go/importer` need the go command or GOROOT layout at run time.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Out of scope
go/types (M78).
