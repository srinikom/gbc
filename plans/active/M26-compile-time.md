---
id: M26-compile-time
title: Compile time
status: active
approved: 2026-11-16
priority: 26
summary: Split generated C into units compiled in parallel; cache runtime and stdlib objects
---

# M26: Compile time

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
