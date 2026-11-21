---
id: M35-translate-modules
title: Translate multi-package modules
status: done
approved: 2026-11-19
shipped: 2026-11-20
priority: 35
summary: gbc translate accepts a Go module with several local packages (and library packages on their own), translated by one whole-module analysis; gbc check accepts library packages
---

# M35: Translate multi-package modules

## Retrospective
- **Shipped:** `gbc check` on library packages (T1); `gbc translate` on a `go.mod` module: local import graph in dependency order, one `go/types` check, one whole-module analysis and repair loop, output tree with `go.mod` (`-o` required for several packages), third-party imports rejected (T2); cross-package couplings (`-rc` type rewrite, interface `mut`, function values, generics, borrowing structs, package state, renamed imports) and diagnostics in non-root packages (T3); library roots (T4); `bank` and `inventory` split into modules (T5). Single-package translations byte-identical (no golden regenerated).
- **Results:** 9 module fixtures equal to `go run` and leak-free, also under ASan/UBSan; `bank`/`inventory` modules also equal to the single-package translations (`// single:`); 2 rejected modules; one library root checked against a Go twin; no exported name added (harness check). FuzzTranslate 120 s (~131k inputs) and FuzzCompile 120 s (~2.3M) clean; `make check` green at every commit.
- **Surprises:** the GBC checker could not infer type parameters of a generic declared in another package (`coll.Top(&s)`, looked up in the caller's scope), a compiler bug fixed as maintenance (2acf051); the translator's borrowing-struct planner missed qualified composite literals (`lex.Lexer{...}`). Several first fixture drafts hit existing single-package limits (copies of `T any` values, functions called from a map, constructors returning borrowing structs, methods on an `-rc`-rewritten type), so fixtures were shaped to the supported subset. Sanitized links fail on this machine when Homebrew's `ld` is first in `PATH` (environment, also for older driver fixtures).
- **Follow-ups:** a maintenance fix pinning the system toolchain for `make sanitize`/`make tsan` (or documenting it); 0031's unresolved questions (importer-independent library API, several roots / incremental retranslation, third-party modules); M36 (erase to Go) can build on the module tree output.
- **Lessons promoted:** cross-package generic inference → `testdata/pkgs/run/generics` (maintenance); module translations cross-checked against single-package translations (`// single:` in TestTranslateModules); exported-name preservation is a harness check; 0016's "Still rejected" now says standard or local imports. Proposed for AGENTS.md (open, for the human): sanitizer runs need the system linker first in `PATH`.
- Commits: `b3ab243` (T1), `cdb6811` (T2), `13d49e2` (T3), `2f9dfc3` (T4), `97de9c7` (T5); maintenance `2acf051`.

Queued 2026-11-17; planned and approved in the 2026-11-19 planning session.

## Goal
`gbc build` already compiles multi-package modules (`go.mod`, local
imports; 0013), but `gbc translate` accepts only one `package main`
importing standard packages, and `gbc check` rejects non-main packages.
On a two-package module (`main` importing `example.com/app/shop`):

```
$ gbc translate -o out .
main.go:6:2: cannot translate: import "example.com/app/shop": only standard packages can be translated
$ gbc translate -o out ./shop
gbc translate expects package main, got package shop
```

After M35, `gbc translate -o out/ .` translates a whole module (every
local package reachable from the root) into a module `gbc build`
accepts, and `gbc translate -o out/ ./shop` translates a library package
on its own. M34's proposed direction (a Go HTTP layer translated into
`stdlib/_src/net/http`) needs the latter.

## Design
[0031-translate-modules](../../docs/design/0031-translate-modules.md)
(`Status: accepted`). Decisions taken in the 2026-11-19 planning session:
- **Whole-module analysis**: one call graph, one set of pattern plans and
  one check-and-repair loop over all packages; `-rc`, `mut` interface
  methods, function values, lifetimes and repairs propagate across
  packages. A package's translation can therefore depend on its
  importers (reported through the existing `-rc`/`-clone` warnings).
- **Library roots** are supported, verified by a new **`gbc check` on
  non-main packages** (driver change, no language change).
- **Proof point**: existing translate fixtures split into packages.

## Constraints
- No change to the GBC language. `gbc check` accepting a non-main root
  is the only compiler change.
- Single-package translations stay byte-identical (existing goldens).
- Output deterministic (packages in import-path order, files sorted),
  gofmt-formatted, diagnostics at Go positions (internal/translate/AGENTS.md).
- Translated modules print exactly what `go run` prints and run
  leak-free.

## Out of scope
Third-party modules (`require`), `replace`, vendoring, `go.work`, test
files, several roots or `./...` in one run, freezing a library's API
independently of its importers (0031 unresolved questions).

## Acceptance (milestone)
- `testdata/translate/mod/bank` (`-rc`) and `testdata/translate/mod/inventory` (`-clone`) — the existing single-package fixtures split into 2–3 packages each — translate, build, run leak-free and print what `go run` and the single-package translations print; also under `make sanitize`.
- Every existing translate fixture's output is unchanged (`TestTranslateRun` goldens untouched).
- `make check` green; `FuzzTranslate` 120 s clean.
- 0031 set to `Status: implemented (M35)`; 0016 (Command, Unresolved questions), 0013 (`gbc check` on libraries), gbc_vs_go.md §11, `docs/limitations.md` and `docs/testing.md` updated.

## Tasks
[M35-translate-modules.tasks.yaml](M35-translate-modules.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `gbc check DIR` on a non-main package (0031 decision 3): driver entry point, `cmd/gbc`, 0013 doc; `testdata/pkgs` fixtures (a library that checks; one with a borrow error inside the library) | — |
| T2 | Module loading in the translator (decisions 1, 4, 5, 7, 8): `go.mod` discovery, local package graph, whole-module `go/types` check, per-file import names, std signatures by import path, output tree with `-o` + `go.mod`, `-o` required for several packages, module-aware `gbcCheck`; `TestTranslateModules` harness (`testdata/translate/mod/NAME/` + golden tree); first fixture: `main` + one library without cross-package couplings; third-party import rejected | T1 |
| T3 | Cross-package couplings (decisions 1, 6): fixtures for `-rc` across packages, interface `mut` methods implemented elsewhere, function values, generics and borrowing structs across packages, library package-level state (atomics/mutex pattern), renamed imports; generated helpers placed in the using package; `mod/fail` fixtures for cross-package `CANNOT` diagnostics | T2 |
| T4 | Library roots (decision 2): `gbc translate -o out ./lib` verified with T1's library check; fixture whose translated library is used by a hand-written GBC `main`; determinism (translating twice) | T2 |
| T5 | Proof point and close: `bank` and `inventory` split into modules (milestone acceptance), sanitize, fuzz, docs (0016, 0013, 0031, gbc_vs_go §11, limitations, testing) | T3, T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
