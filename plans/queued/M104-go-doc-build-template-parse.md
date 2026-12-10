---
id: M104-go-doc-build-template-parse
title: go/doc, go/build and text/template/parse
status: queued
priority: 77
summary: go/doc (doc.New taking ownership of the AST), go/build (GOROOT and the go command at run time) and the public text/template/parse tree; split from M77
---

# M104: go/doc, go/build and text/template/parse

Queued 2026-12-09, split from M77 (0083 decision 10, delegated). Not
planned or approved yet.

## Goal
The three packages of the 2026-12-05 survey that M77 does not need for
parse-inspect-edit-print tools:

| package | lines | first gate (2026-12-09) | first blockers |
|---|---|---|---|
| `go/doc` | 2716 | 25 own | `doc.Func.Decl` points into the AST, `Obj` identity maps |
| `go/build` | 2591 | 15 (2026-12-05) | borrowing-struct 7, translate 5, global-mutation 3 |
| `text/template/parse` | 2547 | 58 | recursive `stateFn` function type, nodes' `tr *Tree` back pointer |

`go/build` is also what M78's source importer needs.

## Open questions (planning)
- `go/doc`: Go documents that `doc.New` takes ownership of the AST, so
  `doc.Func.Decl` and the like become moves out of the files; playable
  examples are built from `Ident.Obj`, which M77 leaves nil (0083
  decision 4): drop `Example.Play` or rebuild it without objects?
- `go/build`: GOROOT layout and the go command at run time (`go list`
  shell-outs, `Context` function fields as thread-safe function values).
- `text/template/parse`: the public tree with `tr *Tree` back pointers
  and the recursive `stateFn` type; reuse GBC's internal index-based
  node store (stdlib/gosrc/text/template/node.go) or lower Go's tree as
  an owned tree (0083 decision 1's reading)?

## Depends on
- M77-go-syntax-packages (go/ast, go/parser, go/token, go/doc/comment).
