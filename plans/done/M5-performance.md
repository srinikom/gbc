---
id: M5-performance
title: Performance tracking
status: done
priority: 5
shipped: 2026-11-13
summary: Benchmarks vs the Go toolchain, binary sizes, compile-time benchmark
---

# M5: Performance tracking

## Goal
Benchmark programs compiled by GBC and by Go, plus a compile-time benchmark,
so that every later milestone can show its cost.

## Acceptance (milestone)
- Numbers recorded (now in [docs/performance.md](../../docs/performance.md)).

---
## Retrospective (M0–M5 together)
- **Shipped:** frontend, checker, IR, borrow checker, C backend, runtime, fixtures, fuzzing, sanitizers, benchmarks (`bench/run.sh`, binary sizes `21d9f42`); `BenchmarkCompile` ≈ 37 ms/op on 19 fixtures.
- **Bugs found by the test infrastructure:** stack overflow on self-containing struct types (fuzz), missing diagnostic when calling a struct field (fuzz), `_ = x` reads invisible to the checker (unit test), empty-string `memcpy(NULL)` UB (UBSan), Go float formatting threshold (Go cross-check), slice allocation size overflow (review).
