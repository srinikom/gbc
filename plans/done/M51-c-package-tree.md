---
id: M51-c-package-tree
title: C output as a package tree
status: done
approved: 2026-12-02
shipped: 2026-12-03
priority: 47.5
summary: Generated C mirrors the Go module (one directory per package, one .c per Go file, a public header per package), user packages are cached and rebuilt incrementally, release builds become a unity build over the tree, and the tree carries #line positions and a standalone build file (0041)
---

# M51: C output as a package tree

Queued 2026-12-02 on the `go-compatible-directives` branch. Design:
[0041](../../docs/design/0041-c-package-tree.md). Independent of
M47-M50: it can be scheduled first.

## Retrospective
- **Shipped:** generated C is a tree shaped like the program (0041): injective, program-independent mangling (T2); a public `pkg.h` and private `pkg_impl.h` per package (T3, T4); named-type helpers in their package (T5); composite helpers and generic instances defined once under `gbc/instances/`, compiled in 256 KB batches (T6, T13); one unit per Go file with the 256 KB split kept (T7); the tree on disk with `gbc build -work` and `gbc emit-c -tree` (T8); `#line` for GBC input (T9); every unit cached, keyed by its transitive includes (T10); `-release` as a unity build with `-fwhole-program` (T11); `build.ninja` and `compile_commands.json` (T12); measurements (T13); docs (T14).
- **Results (T13, docs/performance.md):** 50-package module: warm 4.83 → 1.58 s, body edit 5.61 → 2.40 s, but cold 5.54 → 6.76 s (+22%) and API edit 5.47 → 6.30 s; a program with 3,002 instances: cold 33.5 → 42.6 s (one instance unit: 91.5 s, one per instance: 203 s). Release binaries within noise of the single-file build (spawn and mutexcount outliers checked by machine-code comparison: identical apart from addresses). Ninja alone builds an identical binary. `make check`, `make sanitize`, `make tsan` green at T14.
- **Surprises:** program-wide counters (`gbc_tN`, environments, descriptors) made names depend on the whole program (T1); old mangling merged `a/b_c` with `a_b/c` and instances of two `util.T` (fixed in T2, maintenance `b64729e`, `db0b8a3`). The zero value of map lookups (`gbc_mzero_`) is compared by address, so a copy per unit broke comma-ok on a missing key (T6). Source-less code collided with a file named after its package (now `_package.c`). The release one-file build first got both the static and the external copy of each moved helper (T5). Instance file names hit a 255-byte limit (hashed, T8). An API change still recompiles every user unit: `gbc/program.h` includes every package header (T10); queued as M54 at close-out instead of a T15. GBC-syntax input is still compiled without `-g` (Go input has it): left as is at close-out (human) since M53 retires GBC syntax for users; docs/limitations.md.
- **Follow-ups:** M54 (split `gbc/program.h` so an API change recompiles importers only, and recover the cold-build regressions); object cache trimming; user packages under `gbc/` or `std/` sharing directories with generated code.
- **Lessons promoted:** `TestMangleStable`, `TestMangleCollisions`, `TestInstancesOnce`, `TestCTreeLayout`, `TestCTreeDeterministic`, `TestLineDirectives`, `TestIncrementalBody`, `TestIncrementalAPI`, `TestReleaseUnity`, `TestCTreeStandalone`; `testdata/pkgs/run/samename`; `bench/buildtime.sh`, `bench/module_gen.py`, `bench/instances_gen.py` for later build-time work.
- Commits: `83f6be1` (T1), `a7a2a4b` (T2), `cf633e0` (T3), `d3459b6` (T4), `83a1e67` (T5), `9ccdfaa` (T6), `eea452d` (T7), `b4a108d` (T8), `0b7bc6a` (T9), `59d4f48` (T10), `03cb6e3` (T11), `5362301` (T12), `8dac3a9` (T13), `4a17aba` (T14); maintenance `b64729e`, `db0b8a3`.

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
| 2026-12-03 | Plan change request (T10: split `gbc/program.h`) not added as a task; queued as M54 at close-out | human |
