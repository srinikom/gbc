---
id: M50-go-module-dependencies
title: Go module dependencies and an ecosystem corpus
status: queued
priority: 50
summary: Go-source mode builds programs that require third-party modules: go.mod requires resolved through the module cache, dependencies translated read-only with hints files, only reachable code compiled, and a pinned corpus of popular modules measuring how much of the Go ecosystem compiles (0040 decisions 6 and 8)
---

# M50: Go module dependencies and an ecosystem corpus (draft)

Queued 2026-12-02 on the `go-compatible-directives` branch. Needs M47,
M48 and M49. This is the milestone that tests the theory's main claim:
that keeping Go source lets GBC use Go's ecosystem.

## Goal
`gbc build` builds a Go program whose `go.mod` requires other modules,
using the same module versions `go build` would, without editing the
module cache, and reports per package and per function what blocks the
rest.

## Draft tasks
Loading:

| ID | Task | Deps | Acceptance (draft) |
|---|---|---|---|
| T1 | **Module resolution.** Resolve `require`/`replace`/`exclude` the way the go command does, by running the host `go list -m -json all` / `go list -deps -json` (no new Go dependency for the compiler; the host toolchain is already required by the translator). Offline mode with `GOFLAGS=-mod=mod`/`GOPROXY=off`. | M47 | fixture module with a local `replace` dependency; same package set as `go list -deps` |
| T2 | **Vendor directories** (`-mod=vendor`). | T1 | fixture |
| T3 | **Read-only dependencies.** Dependency sources are never written; the lowering cache (M47 T12) holds their results keyed by module@version. | T1 | `TestGoSourceUnchanged` covers the module cache |
| T4 | **Dependency diagnostics.** Errors in dependencies are reported at their module path and line, grouped per package, with the hint (T6) that would fix them. | T1 | fixture |

Hints and reachability:

| ID | Task | Deps | Acceptance (draft) |
|---|---|---|---|
| T5 | **Hints file format.** One `gbc.hints` per main module, keyed by module@version (review Q6); syntax details recorded in 0040; parser and validator sharing M48's directive code. | M48 | design recorded; fail fixtures for bad hints |
| T6 | **Apply hints** to dependency packages as if they were in-source directives; stale hints after a version bump are reported. | T5 | fixture: a dependency needs `//gbc:shared`, provided by a hint |
| T7 | **`gbc translate -hints`** writes suggested hints for dependencies. | T5, M48 T19 | fixture |
| T8 | **Reachability pruning** (review Q7). Compile only functions reachable from `main` (call graph plus method sets of types converted to interfaces, like Go's linker); unreachable functions are not translated, so their `reflect`/`unsafe` use does not block. | M49 | fixture: a dependency with an unused `reflect` function builds |
| T9 | **Unsupported code** (review Q10). A reachable use of `unsafe`, `reflect`, cgo or a missing stdlib function is one diagnostic naming the call chain from `main`; a `//gbc:unsupported` hint or a `gbc`-tagged twin replaces the function. | T8 | fixtures: rejected; replaced by a hint; replaced by a twin |

Ecosystem measurement:

| ID | Task | Deps | Acceptance (draft) |
|---|---|---|---|
| T10 | **Corpus selection.** A pinned list of modules (proposal: 20-30 small, popular, pure-Go modules, e.g. CLI helpers, parsers, encoders), with licences checked. Downloaded at pinned versions by `make ecosystem` through the go command, not vendored, not part of `make check` (review). | — | list approved by the human |
| T11 | **Corpus harness** (`make ecosystem`): for each module, build each package and its tests' non-test code in Go-source mode; record per package `ok` / `needs-hints` / `blocked:<reason>` in a manifest like Go by Example's. | T1, T8, T9, T10 | manifest checked in; the harness fails when a status changes |
| T12 | **Blocker report.** Aggregate blockers across the corpus: missing stdlib functions by frequency, unsupported features, inference failures. Output feeds stdlib priorities. | T11 | report in docs/performance.md or a new docs/ecosystem.md |
| T13 | **Hints for the corpus.** Write hints for corpus packages that need them; count hints per KLOC as the theory's cost metric. | T6, T11 | numbers recorded |
| T14 | **Differential runs.** For corpus modules with runnable examples or small programs, `go run` vs `gbc run` output equality. | T11 | manifest status `ok` means equal output |
| T15 | **Docs.** README (using dependencies), 0040 implementation notes, limitations, testing.md. | all | docs |

## Decided in review (2026-12-02)
Hints per main module, registry later (Q6); reachable code only (Q7);
unsupported code rejected, replaceable by `//gbc:unsupported` or a twin
(Q10); corpus downloaded by `make ecosystem`.

## Open questions
- How much of the Go standard library must exist before the corpus is
  meaningful? T12 measures it; expect stdlib milestones to follow.
