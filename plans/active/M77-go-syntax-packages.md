---
id: M77-go-syntax-packages
title: go/token, scanner, ast, parser, printer and format
status: active
priority: 78
approved: 2026-12-09
approval: delegated by the human (2026-12-09; the human: "activate all four"); no soundness decisions (design 0083)
summary: Go's syntax packages (token, scanner, ast as an owned tree, parser, printer, format; build/constraint, version, doc/comment, constant) for tools written in Go
---

# M77: go/token, scanner, ast, parser, printer and format

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Design drafted 2026-12-09 ([0083](../../docs/design/0083-go-syntax-packages.md),
accepted under the delegation the same day). Split 2026-12-09 (0083
decision 10): go/doc, go/build and text/template/parse moved to
M104-go-doc-build-template-parse; go/importer to M78. Approved
2026-12-09 under the human's delegation (the human: "activate all
four"), on main e592696b, without corpus demand (no
`blocked:pkg:go/...` in ecosystem/manifest.txt).

**Tier:** 2

## Goal
Let tools that parse, inspect, edit and print Go compile with GBC:
`go/token`, `go/scanner`, `go/ast`, `go/parser`, `go/printer`,
`go/format`, and the small leaves `go/build/constraint`, `go/version`
(with `internal/gover`), `go/doc/comment` and `go/constant`. The
measure is `format.Source` byte-equal to Go's over several thousand
real Go files, and small tool-shaped programs (a `gofmt -l` clone, a
linter, a rewriter, a doc-comment checker) printing what `go run`
prints.

Re-survey (first gate, 2026-12-09; 0083 "Evidence"): the translator
already reads Go's AST as an owned tree; `go/ast` stops at 9
diagnostics, all from `filter.go`'s in-place filters, then about 60
from the aliasing sites and identity maps 0083 decides; `go/parser` 9
(the same cascade); `go/token` 29 (Go 1.26's AVL file tree).
(The 2026-12-05 survey counted 26 439 lines and 360 diagnostics over
14 packages; its note that `text/template/parse` already exists in GBC
was inaccurate: only `text/template`'s internal node store does.)

## Decided
Delegated, 2026-12-09 (0083; no soundness decision needed):

- **Representation:** the AST is Go's own pointer tree read as an owned
  tree (decision 1): owning boxes, owned interfaces, owned slices;
  traversals borrow. Arena handles and shared handles rejected.
- **Comments and imports:** `File.Comments` and the import `GenDecl`s
  own; `Doc`/`Comment` fields and `File.Imports` hold copies; writes
  through the copies are translate errors (decisions 2, 3).
- **Object resolution:** not performed (`Ident.Obj`, `File.Scope`,
  `File.Unresolved` nil), types kept, `ast.NewPackage` unsupported
  (decision 4).
- **Identity maps:** internal ones re-keyed (indices, kind+span);
  `ast.CommentMap` unsupported until 0084 decides node identity
  (decision 5).
- **Walk/Inspect:** `Walk` borrows visitor and node mutably,
  `return <receiver>` in `Visit` becomes `ast.VisitorSelf()`; a writing
  `Inspect` callback makes the call `InspectMut` (decision 6).
- **FileSet:** one owner, files borrowed from it, Go 1.21's sorted file
  slice instead of 1.26's AVL tree, not shared between goroutines,
  `Read`/`Write` unsupported (decision 7).
- **Sources and verification:** Go 1.26.2 purego with `GBC (M77)` edits;
  `format.Source` byte-equal to Go's over real files, node-dump
  differential for the parser, differential fuzzing, performance
  recorded (decisions 8, 9).
- **Split:** decision 10 (above).

## Open questions (planning)
- The alternatives that would be the human's are not proposed: arena or
  shared AST handles, shared comment groups, a goroutine-shared
  `FileSet` (0083 "Unresolved questions").

## Tasks
[M77-go-syntax-packages.tasks.yaml](M77-go-syntax-packages.tasks.yaml).
Design: [0083](../../docs/design/0083-go-syntax-packages.md).

| ID | Task | Deps |
|----|------|------|
| T1 | go/token and go/scanner (FileSet owned, files borrowed, sorted file index) | — |
| T2 | go/ast core as an owned tree; Inspect, InspectMut, Preorder, Walk with VisitorSelf | T1 |
| T3 | Translator: InspectMut for writing callbacks, `return <receiver>` in Visit, lent-node hint | T2 |
| T4 | go/build/constraint, go/version (+ internal/gover), go/doc/comment, go/constant | T1 (and M94 T8, or a library edit) |
| T5 | go/parser: comment and import copies, no object resolution | T2, T4 |
| T6 | go/ast helpers: filters, SortImports, Print; CommentMap and NewPackage unsupported | T2, T5 (and M94 T18, or a library edit) |
| T7 | go/printer and go/format; format.Source differential over real Go files, fuzz, performance | T4, T5, T6 |
| T8 | Translator: writes through Doc/Comment/File.Imports rejected; -explain for Ident.Obj reads | T3, T5 |
| T9 | Tool-shaped gocompat programs, docs, stdcov, close | T7, T8 |

## Depends on
- M94-translator-corpus-gaps-4: T8 (0072 decision 8) for T4 and T18
  (0072 decision 12) for T6 only; the library can be edited instead if
  M94 slips (stated in the task text; deps name only this plan's
  tasks).
- M67, M68, M73 (done). `internal/gover` is not in GBC yet: T4 adds it.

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
go/types and go/importer (M78). go/doc, go/build and
text/template/parse (M104). `ast.CommentMap`, `ast.Object` resolution,
goroutine-shared `FileSet`, x/tools' `astutil`.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
