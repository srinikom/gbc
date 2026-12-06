---
id: M85-out-of-scope-packages
title: Packages GBC will not provide: decide and diagnose
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 64
summary: Decide per package (stub, GBC-specific equivalent, or rejected) for runtime/cgo, race, coverage, pprof, trace, plugin, unique, weak, testing/synctest, crypto/fips140, net/http/pprof, and give precise diagnostics
---

# M85: Packages GBC will not provide: decide and diagnose

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-05 under the human's delegation (design
[0064](../../docs/design/0064-out-of-scope-packages.md), tasks below).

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


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation).
- **Shipped (0064):** one table (`internal/stdscope`) of packages GBC never provides, read by the loader, checker and stdcov; importing any of them (runtime/cgo, race, coverage, pprof, trace, net/http/pprof, plugin, unique, weak, testing/synctest) is an error naming why and the GBC alternative; SetFinalizer/AddCleanup/KeepAlive likewise (T1); honest stubs runtime.GC, runtime/debug FreeOSMemory/SetGCPercent, crypto/fips140 (T2); stdcov reports "out of scope by design" apart from missing (T3).
- **Results:** coverage now 54 of 176 provided, 11 out of scope, 112 not provided yet; corpus classifier labels `blocked:by-design:<pkg>`.
- **Follow-ups:** `unique` via an owned copy (a later plan); a `weak.Pointer` over rc needs the human's soundness decision; SetGCPercent returns -1 where Go returns 100.
- Commits: `git log --grep '^M85'`.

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

## Design
[0064-out-of-scope-packages](../../docs/design/0064-out-of-scope-packages.md)
(`Status: accepted`, delegated). In short: one table
(`internal/stdscope`) of packages and members out of scope by design,
read by the loader (an import gets `package "P" is not provided by GBC
by design: WHY; ALTERNATIVE (docs/design/0064-...)`), the checker
(`runtime.SetFinalizer`, `AddCleanup`, `KeepAlive`) and `scripts/stdcov`
(its own section, not "missing"); honest stubs for `runtime.GC`,
`runtime/debug.FreeOSMemory`/`SetGCPercent` and `crypto/fips140`.

## Decided (2026-12-05, delegated)
- **Per package** (0064 decisions 2, 4, 5): rejected with a reason and
  an alternative: `runtime/cgo`, `runtime/race`, `runtime/coverage`,
  `runtime/pprof`, `runtime/trace`, `net/http/pprof`, `plugin`,
  `unique`, `weak`, `testing/synctest`. Stubbed: `crypto/fips140`
  (Enabled/Enforced false, Version "latest", WithoutEnforcement calls
  f), plus `runtime.GC`, `runtime/debug.FreeOSMemory` (no-ops) and
  `runtime/debug.SetGCPercent` (returns -1: never collects). Equivalent:
  `weak`'s is the existing `//gbc:weak`, named in its diagnostic;
  `unique` stays rejected (a value-holding `Handle[T]` is possible but a
  new library type, left to a later plan). No `weak.Pointer` over rc:
  it would need a soundness design (0064 rejected alternatives).
- **Imports of rejected packages are errors even if unused** (blank
  imports run side effects GBC would drop). A stubbed package is a real
  package: importing it without calls is fine.
- **Members:** `runtime.SetFinalizer`, `runtime.AddCleanup`,
  `runtime.KeepAlive` get the "by design" message; `KeepAlive` is not a
  no-op stub because its `any` parameter would move the value.
- **stdcov:** a new "Out of scope by design" section with the reasons;
  those packages leave "Not provided".

## Constraints
- Never weaken a borrow-checker rejection; no stub hands out pointers or
  aliases (0064 "Ownership invariants"); `unsafe` and `C` keep their
  diagnostics.
- Translator changes: none beyond adding the stubbed packages to
  `stdPkgs` (M89 owns internal/translate in parallel).
- Prefer Go's source shape for stubs; differential evidence through
  gocompat fixtures; `make sanitize` for the stub fixtures.

## Out of scope
The rest of `runtime/debug` (`Stack`, `ReadBuildInfo`,
`SetMemoryLimit`, ...), `runtime.ReadMemStats`, a real `unique`, a
`weak.Pointer` equivalent, profiling integration.

## Acceptance (milestone)
- A fail fixture per rejected package (Go input, exact message) and for
  the rejected `runtime` members; a GBC-syntax fail fixture for one
  rejected import; a blank import rejected too.
- Run fixtures for the stubs (gocompat where output matches Go; a
  non-gocompat one for SetGCPercent's -1); `make sanitize` on them.
- `scripts/stdcov` separates "out of scope by design" (test); the
  table's packages are real Go std packages (test);
  docs/stdlib-coverage.md regenerated.
- docs/gbc_vs_go.md §10, docs/limitations.md, docs/testing.md, 0014
  pointer to 0064; 0064 `Status: implemented`.

## Tasks
[M85-out-of-scope-packages.tasks.yaml](M85-out-of-scope-packages.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `internal/stdscope` table; loader and checker diagnostics; fail fixtures | — |
| T2 | Stubs: `runtime.GC`, `runtime/debug` (FreeOSMemory, SetGCPercent), `crypto/fips140`; run fixtures; sanitize | — |
| T3 | `scripts/stdcov` "out of scope by design" section and test; regenerate coverage; docs (gbc_vs_go §10, limitations, testing, 0014, 0064 implemented) | T1, T2 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
