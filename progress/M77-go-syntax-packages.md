# Progress: M77-go-syntax-packages

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0083 accepted under the delegation; 9 tasks written). No task started. Ready task: T1. T4 uses M94 T8 (0072 decision 8) and T6 uses M94 T18 (0072 decision 12) when they are done; otherwise the library is edited instead.

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0083 decision 1 (A): the AST is Go's pointer tree read as an owned tree (owning boxes, owned interfaces, owned slices); traversals borrow; arena and shared handles rejected.
- 2026-12-09 (planning, delegated): 0083 decisions 2 (a) and 3: `File.Comments` and the import `GenDecl`s own; `Doc`/`Comment` fields and `File.Imports` hold copies; writes through the copies are translate errors.
- 2026-12-09 (planning, delegated): 0083 decision 4 (a): no object resolution (`Ident.Obj`, `File.Scope`, `File.Unresolved` nil); `ast.NewPackage` unsupported.
- 2026-12-09 (planning, delegated): 0083 decision 5: internal identity maps re-keyed (indices, kind+span); `ast.CommentMap` unsupported until 0084 decides node identity.
- 2026-12-09 (planning, delegated): 0083 decisions 6-9 as written (`Walk` with `VisitorSelf`, `InspectMut`; one-owner `FileSet` with borrowed files and a sorted file slice; Go 1.26.2 purego source with `GBC (M77)` edits; byte-equal `format.Source` verification).
- 2026-12-09 (planning, delegated): 0083 decision 10: go/doc, go/build and text/template/parse in M104; go/importer in M78.
- 2026-12-09 (planning, delegated): activated without corpus demand at the human's word ("activate all four").

## Blockers
- (none)

## Log
- 2026-12-09: approved (the human: "activate all four", under the delegation); design 0083 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
