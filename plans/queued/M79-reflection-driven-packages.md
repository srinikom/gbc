---
id: M79-reflection-driven-packages
title: gob, rpc and reflection-driven testing
status: queued
priority: 71
summary: encoding/gob, net/rpc, net/rpc/jsonrpc, testing/quick and testing/slogtest over reflect setters
---

# M79: gob, rpc and reflection-driven testing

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
Packages built on `reflect` setters and `reflect.New`/`MakeMap`
(`gob`: 51 reflect diagnostics; `net/rpc` calls methods through
reflection; `testing/quick` generates values with `reflect.New`). They
follow M64.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `encoding/gob` | 4851 | 79 | reflect 51, borrowing-struct 20, translate 6, global-mutation 2 |
| `net/rpc` | 1144 | 5 | reflect 3, waitgroup 2 |
| `net/rpc/jsonrpc` | 258 | 1 | global-mutation 1 |
| `testing/quick` | 385 | 3 | reflect 2, global-mutation 1 |
| `testing/slogtest` | 391 | 2 | global-mutation 1, reflect 1 |
| **total** | 7029 | 90 | |

## Depends on
- M64-reflect-setters
- M63-shared-waitgroup (net/rpc's pending calls)
- M68-owning-struct-fields

## Open questions (planning)
- `net/rpc` invokes methods by name (`reflect.Value.Call`): needs method tables beyond M42's template ones (arguments and results).
- gob's type registry (`gob.Register` at init: global mutation).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
