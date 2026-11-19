---
id: M35-translate-modules
title: Translate multi-package modules
status: active
approved: 2026-11-19
priority: 35
summary: gbc translate accepts a Go module with several local packages (and library packages on their own), translated by one whole-module analysis; gbc check accepts library packages
---

# M35: Translate multi-package modules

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
