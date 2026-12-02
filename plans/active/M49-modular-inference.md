---
id: M49-modular-inference
title: Per-package inference summaries
status: active
approved: 2026-12-02
priority: 49
summary: The translator's whole-program fixed point becomes per-package, in import order, with each package's inferred GBC signatures saved as a summary and cached, so large module graphs (dependencies included) translate incrementally and deterministically (0040 Q8)
---

# M49: Per-package inference summaries

Queued 2026-12-02 on the `go-compatible-directives` branch. Prerequisite
for M50: a program that imports a few hundred dependency packages cannot
re-run one whole-program analysis on every build.

## Goal
Inference runs one package at a time in dependency order. A package's
result is a **summary**: the GBC form of its exported API (parameter and
receiver modes, result borrows, interface method mutability, lifetime
structs, shared/weak types). Importers read summaries, never bodies.
Summaries are cached by content hash.

## Background
Today (0031) a module is analysed as a whole: one fixed point over all
call graphs. Go forbids import cycles, so a bottom-up order always
exists; the open problems are what crosses package boundaries.

## Tasks
The tasks file `M49-modular-inference.tasks.yaml` is authoritative; the table is the plan
as approved. Deps on other milestones are listed in task descriptions.
| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T1 | **Inventory.** List every fact the current module analysis passes across packages (modes, interface mutability, borrowing structs, result borrows, mutex grouping, globals). Written into 0040 as "summary contents". | — | list reviewed by the human |
| T2 | **Summary format.** Serializable, versioned, deterministic (sorted), with a content hash. | T1 | round-trip tests |
| T3 | **Bottom-up driver.** Analyse packages in topological import order; each reads its imports' summaries. | T2 | all module fixtures (0031) translate identically to the whole-program analysis |
| T4 | **Cross-package interface mutability.** An interface in A, a mutating implementation in B: B's analysis would change A's summary. Rule from 0040 Q5 (require `//gbc:mut` / infer at link time / error). | T3, decision | fixtures for each case |
| T5 | **Exported API stability.** A body change that changes an exported mode changes the summary; downstream packages re-analyse. Report it (`-x`). | T3 | test: body-only change → no downstream re-analysis |
| T6 | **Summary cache.** Key: package Go sources, directive set, imports' summary hashes, tool version, flags. | T2, T3 | cold/warm identical; warm skips analysis |
| T7 | **Standard library summaries.** Generate summaries for GBC's stdlib from its GBC sources (today `stdsig.go` reads them ad hoc). | T2 | `stdsig.go` replaced or backed by summaries; translate goldens unchanged |
| T8 | **Parallel analysis.** Independent packages analyse concurrently; deterministic output. | T3 | `-jobs 1` and `-jobs 8` identical |
| T9 | **Scale benchmark.** A generated module of 200 packages: cold and warm times recorded in docs/performance.md. | T6, T8 | numbers recorded |
| T10 | **Docs.** 0040 implementation notes, 0031 update, testing.md. | all | docs |

## Open questions
- Can every current whole-program inference be expressed per package, or
  do some results get weaker (more conservative modes)? T1 answers it;
  any weakening is a plan change for the human.
- Summaries for generic functions (instantiated in the importer).

## Approval
Approved 2026-12-02 by the human (planning session, review of the Go
source mode track). Design: 0040 decision 1 (inference step) and open question 8. Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
