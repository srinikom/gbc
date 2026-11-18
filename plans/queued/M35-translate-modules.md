---
id: M35-translate-modules
title: Translate multi-package modules
status: queued
priority: 35
summary: gbc translate accepts a Go module with several local packages (and library packages on their own), translating them in dependency order with whole-module mode inference
---

# M35: Translate multi-package modules (draft)

Queued in the 2026-11-17 planning session.

## Goal
`gbc build` already compiles multi-package modules (`go.mod`, local
imports; 0013), but `gbc translate` accepts only one `package main`
importing standard packages (0016 "Command"; 0016 lists multi-package
programs as unsupported). On a two-package module (`main` importing
`example.com/app/shop`):

```
$ gbc translate -o out .
main.go:6:2: cannot translate: import "example.com/app/shop": only standard packages can be translated
$ gbc translate -o out ./shop
gbc translate expects package main, got package shop
```

Today the only route is merging the packages into one `package main` by
hand, translating, and splitting the result again. This plan would let
`gbc translate -o out/ .` translate a whole module (every local package
reachable from `main`) into a module `gbc build` accepts, and translate a
non-main package on its own. M34's proposed direction (a Go HTTP layer
translated into `stdlib/_src/net/http`) needs the latter.

## Sketch
- Load the module with the host `go/types`, resolving local imports via
  `go.mod` as 0013 does (no third-party `require`s; the compiler uses
  only the Go standard library, so no `golang.org/x/tools/go/packages`).
- Imports are acyclic: emit packages in dependency order, each package's
  exported signatures fixed before its importers are translated — as the
  translator already treats `sort`/`slices` signatures read from the
  library source (M29).
- Mode inference (0016 "Approach") is per-function and callee-driven, so
  most of it is per-package; some decisions are whole-module (below).

## Open questions (resolve before activating)
- **`-rc` is whole-program.** A `*shop.Item` aliased in `main` makes
  `Item` `rc[cell[Item]]` inside `shop`. One analysis over all packages
  before emitting anything, or an error asking the user to pass `-rc`
  per package?
- **Interfaces across packages.** A method is `mut` when an
  implementation in the declaring package has a `mut` receiver. An
  implementation in an importing package that needs `mut` arrives after
  the interface's package is fixed: whole-module pre-pass, or a
  diagnostic?
- **Lifetimes and generics across packages.** Exported borrowing structs
  and reference results (M23, 0025) and generic functions instantiated
  in another package (M24, M28): do the inferred lifetime parameters and
  constraints survive package boundaries unchanged?
- **Library packages alone.** Translating a non-main package has no
  callers to observe; modes come from bodies only. Is that acceptable as
  the definition, and what about exported mutable globals (0016 rejects
  most package-level mutation)?
- **Output layout.** Mirror the module directory tree under `-o`, copy
  `go.mod`; how are packages that fail reported (all diagnostics, or
  stop at the first failing package)? `-partial` behaviour per package.
- **Third-party modules** (`require` lines): stay out of scope?
- **Tests.** `testdata/translate/` holds single-file programs; needs a
  module fixture layout (golden tree), the bench twins that are split
  into packages, and a fail fixture per cross-package diagnostic.

Tasks are written when this plan is activated, not before.
