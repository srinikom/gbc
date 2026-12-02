---
id: M51-c-package-tree
title: C output as a package tree
status: active
approved: 2026-12-02
priority: 47.5
summary: Generated C mirrors the Go module (one directory per package, one .c per Go file, a public header per package), user packages are cached and rebuilt incrementally, release builds become a unity build over the tree, and the tree carries #line positions and a standalone build file (0041)
---

# M51: C output as a package tree

Queued 2026-12-02 on the `go-compatible-directives` branch. Design:
[0041](../../docs/design/0041-c-package-tree.md). Independent of
M47-M50: it can be scheduled first.

## Goal
No build produces one massive C file. The C tree has the Go program's
shape, each package compiles separately against its imports' headers,
and an edit recompiles only what it affects.

## Tasks
The tasks file `M51-c-package-tree.tasks.yaml` is authoritative; the table is the plan
as approved. Deps on other milestones are listed in task descriptions.
| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T1 | **Inventory the shared header.** Classify everything in today's per-program header: per-package types, per-type helpers, generic instances, vtables, runtime declarations. Record in 0041. | — | table in 0041 |
| T2 | **Deterministic mangling.** Document the package-path → C identifier scheme (no ABI promise across gbc versions, review Q5); test that names are stable across builds and unique across packages (`a/b_c` vs `a_b/c`). | — | `TestMangleStable`, `TestMangleCollisions` |
| T3 | **Per-package public header** (`pkg.h`): exported types with layouts, unexported types they contain, prototypes, method tables, extern globals, include guards, includes of imported packages' headers. | T1, T2 | each run fixture compiles with per-package headers |
| T4 | **Private header** (`pkg_impl.h`) for the package's own files. | T3 | as T3 |
| T5 | **Helpers of named types** move to their package (external linkage) instead of `static` copies per unit. | T3 | binary size before/after recorded; leak check and sanitizers green |
| T6 | **Composite helpers and generic instances** emitted once, one file per instance under `gbc/instances/`, external linkage (review Q3). | T5 | `TestInstancesOnce`: each instance defined once in the link |
| T7 | **One C file per Go file** (review Q1), with the size split kept or dropped (Q4, decided here from measurements). | T3, T4 | `TestCTreeLayout` |
| T8 | **Tree on disk.** `gbc build -work DIR` and `gbc emit-c -tree DIR` write the layout; `emit-c` (stdout) unchanged. | T7 | layout test; `TestCTreeDeterministic` (runs, `GBC_JOBS`) |
| T9 | **`#line` directives** to the GBC (or, with M47, Go) source in every C file. | T8 | `TestLineDirectives` (gdb/addr2line on a panic) |
| T10 | **User-package cache.** Key: the package's C files, `pkg_impl.h`, and transitive hashes of included `pkg.h` files, compiler identity and flags. | T8 | `TestIncrementalBody`, `TestIncrementalAPI` |
| T11 | **Release as a unity build** over the tree (`release.c` includes every `.c`). | T8 | `TestReleaseUnity`; bench/run.sh numbers within noise of the single-file build |
| T12 | **Standalone build file**: `build.ninja` and `compile_commands.json` (review Q2). | T8 | `TestCTreeStandalone`: building with ninja alone gives an identical binary (skipped when ninja is not installed) |
| T13 | **Compile-time measurements**: cold, warm and one-line-edit builds for bench programs and a 50-package module; docs/performance.md. | T10, T11 | numbers recorded |
| T14 | **Docs.** 0041 implementation notes, 0027 update (resolves its user-package question), README, testing.md. | all | docs |

## Decided in review (2026-12-02)
One `.c` per Go file (Q1); `build.ninja` + `compile_commands.json` (Q2);
one file per instance (Q3); the tree is an inspectable artifact with no
ABI promise (Q5).

## Open questions
0041 Q4 (size split) and Q6 (instance-file count at scale).

## Approval
Approved 2026-12-02 by the human (planning session, review of the Go
source mode track). Design: 0041. Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
