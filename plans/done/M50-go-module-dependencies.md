---
id: M50-go-module-dependencies
title: Go module dependencies and an ecosystem corpus
status: done
approved: 2026-12-02
shipped: 2026-12-04
priority: 50
summary: Go-source mode builds programs that require third-party modules: go.mod requires resolved through the module cache, dependencies translated read-only with hints files, only reachable code compiled, and a pinned corpus of popular modules measuring how much of the Go ecosystem compiles (0040 decisions 6 and 8)
---

# M50: Go module dependencies and an ecosystem corpus

Queued 2026-12-02 on the `go-compatible-directives` branch. Needs M47,
M48 and M49. This is the milestone that tests the theory's main claim:
that keeping Go source lets GBC use Go's ecosystem.


## Retrospective
Closed 2026-12-04 (planning session, close-out at the human's request, branch `go-compatible-directives`).
- **Shipped:** module dependency resolution through `go list` and the module cache, read-only, with vendoring (T1-T4), `gbc.hints` for code the user cannot edit, parsed, applied and written by `gbc translate -w` (T5-T7), pruning to reachable code in required modules (T8), reachable reflect/unsafe/cgo reported with the call chain and replaceable by `//gbc:unsupported` or a twin (T9), the 28-module ecosystem corpus with `make ecosystem`, its manifest, blocker report, directives per KLOC and differential runs (T10-T14), and docs/ecosystem.md (T15).
- **Results:** a program requiring third-party modules builds with the versions `go build` uses; 1 of 57 corpus packages compiles today, every other one with a recorded blocker (docs/ecosystem.md), which is the measurement the milestone asked for; milestone make check green at 3adef4b. 0040 question 11 (hints syntax) closed. The T9 reading of "a hint replaces the function" (a reachable unsupported function stays an error) confirmed by the human at close-out.
- **Surprises:** the corpus is blocked mostly by missing stdlib packages (reflect, encoding, math/rand) and by borrowing structs, not by module loading. The corpus runs found three translator bugs, fixed as maintenance (c994f61, 1e07d21, cec42d2). A statement directive (clone/take) cannot be a hint; the message points to a twin in a fork.
- **Follow-ups:** the stdlib milestones M40-M42 (on main) are what unblock most of the corpus; the T10 corpus record is docs/ecosystem.md (Plan changes).
- Commits: T1 91f8009 ... T15 91d26a2 (19 commits `M50-go-module-dependencies/...`).

## Goal
`gbc build` builds a Go program whose `go.mod` requires other modules,
using the same module versions `go build` would, without editing the
module cache, and reports per package and per function what blocks the
rest.

## Tasks
The tasks file `M50-go-module-dependencies.tasks.yaml` is authoritative; the table is the plan
as approved. Deps on other milestones are listed in task descriptions.
Loading:

| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T1 | **Module resolution.** Resolve `require`/`replace`/`exclude` the way the go command does, by running the host `go list -m -json all` / `go list -deps -json` (no new Go dependency for the compiler; the host toolchain is already required by the translator). Offline mode with `GOFLAGS=-mod=mod`/`GOPROXY=off`. | M47 | fixture module with a local `replace` dependency; same package set as `go list -deps` |
| T2 | **Vendor directories** (`-mod=vendor`). | T1 | fixture |
| T3 | **Read-only dependencies.** Dependency sources are never written; the lowering cache (M47 T12) holds their results keyed by module@version. | T1 | `TestGoSourceUnchanged` covers the module cache |
| T4 | **Dependency diagnostics.** Errors in dependencies are reported at their module path and line, grouped per package, with the hint (T6) that would fix them. | T1 | fixture |

Hints and reachability:

| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T5 | **Hints file format.** One `gbc.hints` per main module, keyed by module@version (review Q6); syntax details recorded in 0040; parser and validator sharing M48's directive code. | M48 | design recorded; fail fixtures for bad hints |
| T6 | **Apply hints** to dependency packages as if they were in-source directives; stale hints after a version bump are reported. | T5 | fixture: a dependency needs `//gbc:shared`, provided by a hint |
| T7 | **`gbc translate -hints`** writes suggested hints for dependencies. | T5, M48 T19 | fixture |
| T8 | **Reachability pruning** (review Q7). Compile only functions reachable from `main` (call graph plus method sets of types converted to interfaces, like Go's linker); unreachable functions are not translated, so their `reflect`/`unsafe` use does not block. | M49 | fixture: a dependency with an unused `reflect` function builds |
| T9 | **Unsupported code** (review Q10). A reachable use of `unsafe`, `reflect`, cgo or a missing stdlib function is one diagnostic naming the call chain from `main`; a `//gbc:unsupported` hint or a `gbc`-tagged twin replaces the function. | T8 | fixtures: rejected; replaced by a hint; replaced by a twin |

Ecosystem measurement:

| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T10 | **Corpus selection** (delegated, review 2026-12-02). 20-30 modules picked by fixed criteria: pure Go, no cgo or `unsafe` in the module itself, permissive licence (MIT, BSD, Apache-2.0), widely imported, small (under ~20k lines); list and reasons recorded in this plan's Plan changes table; the human may change it later. Downloaded at pinned versions by `make ecosystem` through the go command, not vendored, not part of `make check` (review). | — | list and criteria recorded |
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

## Approval
Approved 2026-12-02 by the human (planning session, review of the Go
source mode track). Design: 0040 decisions 6 and 8. Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-04 | T10: the corpus list and reasons are recorded in docs/ecosystem.md (criteria, modules, versions, line counts, licences, reasons, excluded modules) and ecosystem/corpus.txt (the pinned list), not in this table (close-out, human). | human |
