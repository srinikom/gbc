---
id: M15-scheduler
title: User-space scheduler
status: done
priority: 15
shipped: 2026-11-14
summary: M:N goroutines on GBC_MAXPROCS workers, guarded stacks, timers, syscall handoff
---

# M15: User-space scheduler

## Goal
Goroutines multiplexed onto `GBC_MAXPROCS` worker threads: assembly context
switch, mmap'd fixed-size stacks with guard pages, per-goroutine panic/alloc
state, global run queue plus per-worker runnext with spinning workers, timers
for `time.Sleep`, syscall handoff for blocking I/O, unchanged deadlock
detection, ASan/TSan fiber annotations, `runtime` package, `-sched=threads`
and `-stack`.

## Acceptance (milestone)
- Proposal; all concurrency fixtures pass on both backends; new stress/overflow/sleep fixtures; ASan/TSan clean; pingpong ≤ 2× Go.

## Design
[0017-scheduler](../../docs/design/0017-scheduler.md).

## Decisions (accepted recommendations)
- The user-space scheduler is the default runtime (`-sched=threads` kept); 256 KiB goroutine stacks (`-stack`, `GBC_STACK`).
- Cooperative scheduling plus `runtime.Gosched`; `runtime` offers `Gosched`, `NumGoroutine` and a query-only `GOMAXPROCS`.

---
## Retrospective
- **Shipped:** as scoped, with a stack-overflow diagnostic.
- **Surprises:** TSan found that thread-local panic state is unsound once goroutines migrate (cached TLS addresses); per-goroutine state now sits behind a volatile-read thread pointer. Caching up to 1024 exited stacks (with 64, `spawn` remapped 936 stacks per round: 9.4 s on one worker), one lock acquisition per `go` statement, and 400 spins before the scheduler lock sleeps (spawn on 8 workers 1.74 → 1.24 s).
- **Evidence:** 8 new fixtures, seeded stress and blocking-read tests, both runtimes in every concurrent fixture, ASan/UBSan and TSan clean. pingpong 1.48 → 0.03 s (Go 0.14), workerpool 0.26 → 0.14 s. The single scheduler lock limits spawn-heavy programs on many workers (recorded in 0017).
- Commits: `89ebd04` (proposal), `107b8ac`, `cb2b26b`, `a418f19`, `f385f72`.
