---
id: M25-scheduler-scaling
title: Scheduler scaling
status: active
approved: 2026-11-16
priority: 25
summary: Per-worker run queues with work stealing, mutex wait queues off the global lock; spawn on 8 workers faster than Go
---

# M25: Scheduler scaling

## Goal
Spawn-heavy programs scale with workers instead of slowing down. Today the
single scheduler lock makes `spawn` 7× slower on 8 workers (1.24 s) than on
one (0.17 s), and slower than Go (0.9–1.1 s) (docs/performance.md).

## Design
No language change. The run-queue design is the one 0017 accepted and
M15 deferred ("Model: M:N with per-worker run queues", step M15.2):
- Per-worker bounded ring (256 entries, lock-free for the owner, CAS for thieves) plus `runnext`; steal half of a random victim's queue; a global queue with its own lock for overflow and for goroutines readied by threads without a worker (timers, syscall returns).
- Idle workers spin (at most P/2 spinning) then park; deadlock detection uses atomic counts of runnable and blocked goroutines instead of the lock's global view.
- `mutex[T]`/`rwmutex[T]` contended paths park on per-mutex wait queues instead of the scheduler lock (barging and brief spinning kept, 0011).

Decisions taken in the 2026-11-16 planning session: per-channel locks are
measure-gated (only via a plan change request backed by profiles, T4);
the performance bar is to beat Go on `spawn`.

## Constraints
- Every concurrency fixture passes on both runtimes, under ASan/UBSan and TSan, with `GBC_MAXPROCS` = 1, 2, 3, 4 and 8, repeated.
- `-sched=threads` unchanged; non-concurrent programs unaffected (they compile without `GBC_THREADS`).
- `TestNoGCDependencies` stays green (atomics and futexes only).

## Out of scope
Per-channel locks unless T4's measurements justify a plan change;
preemption; aarch64; more than ~32 000 live goroutines.

## Acceptance (milestone)
- 8 workers, best of 3: `spawn` ≤ 0.5 s; `daisy` ≤ 0.2 s; `pingpong` ≤ Go; `workerpool`, `mutexcount`, `atomiccount`, `parsum` no slower than the M15 numbers in docs/performance.md (10% noise allowance). Results recorded with date and commit.
- `make check`, `make sanitize` and `make tsan` green on the concurrency fixtures; `TestSchedStress` green on 1, 2 and 8 workers.
- 0017 updated (run queues, scheduler lock, unresolved questions) and [docs/limitations.md](../../docs/limitations.md) scheduler entry revised.

## Tasks
In `M25-scheduler-scaling.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
