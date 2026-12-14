---
id: M26-compile-time
title: Compile time
status: done
approved: 2026-11-16
shipped: 2026-11-17
priority: 26
summary: Split generated C into units compiled in parallel; cache runtime and stdlib objects
---

# M26: Compile time

## Retrospective
- **Shipped:** C units per package with a shared header, the runtime split into parts (T2); parallel unit compilation, `GBC_JOBS` (T3); an object cache for runtime and stdlib units keyed by SHA-256 of source, compiler identity, flags and unit name, `GBC_CACHE`, `gbc clean -cache`, `-x` (T4); `-release`, one C file from the unsplit static runtime, used by `bench/run.sh` (T5); docs and final measurements (T6). Design 0027 implemented.
- **Results (best of 3, 832facb, 4-core/8-thread machine):** textproc cold 1.90 s (one job) → 0.62 s (8 jobs; bar ≤ 0.65), warm 0.48 s (bar ≤ 0.5); fib warm 0.12 s (bar ≤ 0.12). `-release` within 5% run time of the one-file build except mutexcount +6% by median (within its spread) and generics text +4.1%, both accepted. Default (unit) builds may run up to 20% slower and are up to 25% larger: the documented price of the build mode. `go test ./internal/driver`: 143.5 s at T1, 262.5 s before the cache (more tests since), 211 s after: recorded, but the expected substantial drop below the T1 baseline did not happen, because the suite grew by more than the cache saved.
- **Surprises:** separate compilation cost run time through lost `static` (constant folding of the panic flag, per-call-site formatting specialization), not through lost cross-unit inlining; inlining `gbc_mutex_lock` made mutexcount slower (the holder re-takes the lock before spinning waiters see it free), so it is `noinline`; the textproc bars were set before measuring that its main unit alone compiles in 0.36 s.
- **Follow-ups:** caching user packages and LTO (0027 Unresolved questions); splitting a single huge function.
- **Lessons promoted:** TestBuildJobsIdentical, TestCacheKey/Corrupt/Builds, TestReleaseOneFile/TestReleaseFixtures, runtime.TestSplitRuntime/TestOneFile; the `@unit-inline` convention documented in `runtime/gbc_rt.h`. Lesson for future plans: measure the floor (one unit's compile time) before setting a time bar.
- Commits: `1bf9a2d`, `f407b23` (T1), `d4efb55`, `38bf861` (T2), `8accf10`, `56cbb23` (T3), `50f3d84`, `3fdabc8` (T4), `d0e44f4`, `832facb` (T5), `6ef31fc` (T6).

## Goal
Builds stop recompiling the runtime and the standard library every time,
and use all cores for the rest. Measured 2026-11-16: `textproc` spends
0.04 s in gbc and 0.9 s in gcc; the borrow checker is not the bottleneck
(0.18–0.50 s on a 5000-line function, where gcc takes 10 s).

## Design
[0027-build-cache](../../docs/design/0027-build-cache.md). Decisions taken in
the 2026-11-16 planning session: cache runtime/stdlib objects and compile
units in parallel; shrinking the emitted C is not in M26; the borrow
checker's loan-dataflow rework is dropped (measurements recorded and
docs/limitations.md corrected instead).

## Constraints
- Same program behavior: all fixtures, gocompat comparisons, sanitizers and `TestNoGCDependencies` unchanged.
- Run time of every benchmark within 5% of today and binary sizes within 10% in `-release` builds; default (unit) builds within 20% run time and 25% size (revised 2026-11-16, see Plan changes).
- Tests use a hermetic cache.

## Out of scope
Caching user packages; LTO; splitting single huge functions; reducing
emitted C size; borrow-checker data-structure changes.

## Acceptance (milestone)
- `bench/textproc.go`: warm-cache build ≤ 0.5 s (revised from 0.35 s, see Plan changes); cold build ≤ 0.65 s with 8 jobs on the 4-core/8-thread reference machine (revised from 0.6 s, see Plan changes). `bench/fib.go` warm build ≤ 0.12 s (revised from 0.08 s, see Plan changes). Times recorded in docs/performance.md (best of 3, date, commit, machine).
- `go test ./internal/driver` wall time recorded before and after (expected to drop substantially).
- `make check`, `make sanitize`, `make tsan` green; 0027 set to `Status: implemented (M26)`; README documents `GBC_CACHE`, `GBC_JOBS`, `gbc clean -cache`, `-x` and `-release`.

## Tasks
In `M26-compile-time.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-11-16 | Build modes (0027 decision 5): units, cache and parallel jobs are the default; new `-release` builds one C file for full speed and is used by `bench/run.sh`. T2 acceptance 3 becomes "default builds within 20% run time and 25% size of T1"; new task T5 adds `-release` with the old 5% / 10% bounds; the docs task becomes T6 and depends on it. | human (planning session) |
| 2026-11-16 | T4 warm-build bar for textproc: ≤ 0.35 s → ≤ 0.5 s (its main unit alone compiles in 0.36 s at -O2). | human (planning session) |
| 2026-11-17 | T3 cold-build bar for textproc: ≤ 0.6 s → ≤ 0.65 s with 8 jobs on the 4-core/8-thread reference machine (measured best 0.60–0.61 s, median ~0.64 s; 1.05 s before M26). | human (planning session) |
| 2026-11-17 | T4 warm-build bar for fib: ≤ 0.08 s → ≤ 0.12 s (measured best 0.114 s: its own unit ~0.075 s, of which the shared header ~0.03 s, plus a 0.03 s link; a precompiled header and lld would give ~0.09 s, not pursued). | human ("it is ok to have these times") |
| 2026-11-17 | T5 bounds measured as: binary size by `size` text+data (file bytes jump by 4 KB pages), noisy benchmarks (mutexcount, spawn, atomiccount, pingpong) by the median of interleaved `perf stat -r 20` rounds. Accepted: mutexcount +6% by median (within its spread), generics text +4.1% (file +21%). | human (accepted both) |
