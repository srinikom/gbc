---
id: M85-out-of-scope-packages
title: Packages GBC will not provide: decide and diagnose
status: queued
priority: 77
summary: Decide per package (stub, GBC-specific equivalent, or rejected) for runtime/cgo, race, coverage, pprof, trace, plugin, unique, weak, testing/synctest, crypto/fips140, net/http/pprof, and give precise diagnostics
---

# M85: Packages GBC will not provide: decide and diagnose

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

**Tier:** 4 (no GBC equivalent by design)

## Goal
These packages talk to Go's GC, scheduler or toolchain, or need
unchecked pointers: `runtime/cgo`, `runtime/race`, `runtime/coverage`,
`runtime/pprof`, `runtime/trace`, `net/http/pprof`, `plugin`, `unique`,
`weak`, `testing/synctest`, `crypto/fips140`. Decide for each whether
it is rejected with a diagnostic that says why ("not provided by
design: GBC has no tracing GC"), stubbed (e.g. `crypto/fips140.Enabled()
== false`), or given a GBC-specific equivalent (profiling via `perf`,
`weak` via rc weak references, `synctest` over GBC's scheduler), and
record the decisions in docs/gbc_vs_go.md and docs/stdlib-coverage.md.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `runtime/cgo` | 516 | 37 | global-mutation 27, unsafe 10 |
| `runtime/race` | 20 | 1 | pkg:runtime/race/internal/amd64v1 1 |
| `runtime/coverage` | 68 | 1 | pkg:internal/coverage/cfile 1 |
| `runtime/pprof` | 2552 | 22 | borrowing-struct 9, translate 7, unsafe 4, global-mutation 2 |
| `runtime/trace` | 992 | 13 | translate 11, borrowing-struct 1, global-mutation 1 |
| `net/http/pprof` | 477 | 18 | translate 8, pkg-member:net/http 2, pkg-member:runtime 2, pkg:html 1 |
| `plugin` | 124 | 2 | type 2 |
| `unique` | 552 | 15 | translate 8, unsafe 6, global-mutation 1 |
| `weak` | 107 | 1 | unsafe 1 |
| `testing/synctest` | 311 | 4 | pkg:internal/synctest 1, pkg:unsafe 1, translate 1, unsupported 1 |
| `crypto/fips140` | 87 | 10 | translate 3, unsupported 3, pkg:crypto/internal/fips140 1, pkg:crypto/internal/fips140/check 1 |
| **total** | 5806 | 124 | |

## Open questions (planning)
- Per package: reject, stub or equivalent; `unique` and `weak` might be worth real equivalents (interning, rc weak refs).
- Should `gbc` accept a program that imports a stubbed package but never calls it?

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
