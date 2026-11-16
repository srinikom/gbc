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
- Run time of every benchmark within 5% of today; binary sizes within 10% (docs/performance.md).
- Tests use a hermetic cache.

## Out of scope
Caching user packages; LTO; splitting single huge functions; reducing
emitted C size; borrow-checker data-structure changes.

## Acceptance (milestone)
- `bench/textproc.go`: warm-cache build ≤ 0.35 s; cold build ≤ 0.6 s with 8 jobs. `bench/fib.go` warm build ≤ 0.08 s. Times recorded in docs/performance.md (best of 3, date, commit, machine).
- `go test ./internal/driver` wall time recorded before and after (expected to drop substantially).
- `make check`, `make sanitize`, `make tsan` green; 0027 set to `Status: implemented (M26)`; README documents `GBC_CACHE`, `GBC_JOBS`, `gbc clean -cache` and `-x`.

## Tasks
In `M26-compile-time.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
