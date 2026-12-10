---
id: M78-go-types
title: go/types
status: queued
priority: 79
summary: Go's type checker (a large cyclic object graph, 24 000 lines) and go/importer, behind handles into arenas if the human chooses so; a feasibility spike first
---

# M78: go/types

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Design drafted 2026-12-09 ([0084](../../docs/design/0084-go-types.md),
`Status: proposed`); kept queued until M77 (and M104's `go/build`) and
the human's soundness decisions on 0084 decisions 1 and 2 (deferred
2026-12-09). Not approved yet. `go/importer` moved here from M77
(0083 decision 10).

**Tier:** 2 (hard)

## Goal
Decide whether a faithful port of `go/types` is feasible and, if so,
port it. 0084 answers the first half: not with Go's pointer graph
(data-dependent cycles, `rc` refused in interfaces, `arc` has no
`weak`), yes in principle with Copy handles into registry-held arenas,
which today's GBC can express in library code. The second blocker is
how `types.Info` is keyed by AST nodes (shared with `ast.CommentMap`,
0083 decision 5). Activate as a feasibility spike whose last task files
a plan change with the full port's tasks or moves go/types to the
out-of-scope list (0064).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `go/types` | 24021 | 336 | borrowing-struct 248, translate 73, global-mutation 15 |
| `go/importer` | 137 | 10 | translate 3, pkg-member:runtime 1, pkg:go/build 1, pkg:go/internal/gccgoimporter 1 |

## Decided
Delegated, 2026-12-09 (0084): `go/importer` joins M78, source importer
only (decision 5). Applying if the human chooses 1 (A): `==`/`!=` on
go/types values maps to `types.Same` (decision 3); one RWMutex in the
registry, reads shared, expansion and checking exclusive (decision 4);
a mechanical rewrite of the data layer into handles, checker
algorithms kept as Go's source, `GBC (M78)` marks (decision 6).

## Open questions (planning)
- **The human (soundness), deferred 2026-12-09:** 0084 decision 1, the
  representation ((A) Copy handles into registry-held arenas, checked
  at run time; (B) handles carrying an `arc`; (C) out of scope;
  recommended A for the spike, C if it fails) and decision 2,
  `types.Info` keys ((A) hidden node IDs; (B) maps borrowing the
  files; (C) lookups only; recommended A).
- The spike's go/no-go thresholds (0084 "Unresolved questions").

## Draft tasks (not approved)
From the 2026-12-09 draft; to be written as `.tasks.yaml` at approval.

| ID | Task | Deps |
|----|------|------|
| T1 | Spike 1: the human's decisions; go/types constructor/query API over Copy handles in registry-held arenas; `==` as handle equality | — |
| T2 | Spike 2: a declarations-only checker subset, Info for idents, three sample tools ported, performance measured | T1 |
| T3 | Go/no-go: results in 0084, plan change request (full port tasks, including go/importer over go/build, or Tier 4) | T2 |

## Depends on
- M77-go-syntax-packages
- M104-go-doc-build-template-parse (its `go/build`, for the source importer)
- M68, M73 (done)

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
