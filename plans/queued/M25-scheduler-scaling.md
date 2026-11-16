---
id: M25-scheduler-scaling
title: Scheduler scaling
status: queued
priority: 25
summary: Per-worker run queues with work stealing; mutex and rwmutex slow paths off the global lock
---

# M25: Scheduler scaling (draft)

## Goal
Spawn-heavy programs scale with workers instead of slowing down (`spawn` is
7× slower on 8 workers than on 1, see [docs/performance.md](../../docs/performance.md)):
per-worker run queues with batch stealing (0017's M15.2 step), and contended
`mutex`/`rwmutex` paths that do not take the global scheduler lock.

## Open questions (resolve before activating)
- Keep `runnext` semantics and the deadlock detector's global view with distributed queues?
- Target numbers: spawn on 8 workers ≤ 1.5× the 1-worker time?

Tasks are written when this plan is activated, not before.
