---
id: M30-channel-locks
title: Channel locks
status: active
approved: 2026-11-16
priority: 30
summary: Per-channel locks so channel operations stop contending on the scheduler lock
---

# M30: Channel locks

Split out of M25 (T4's plan change request) in the 2026-11-16 close-out.

## Goal
Channel send, receive, close and `select` no longer take the global
scheduler lock (`gbc_sched_mu`). After M25 it is the top contention point
on channel paths. M25 T4 measurements, 8 workers (`-DGBC_LOCKSTATS`):

| Bench | Time (Go) | Lock acquisitions | Contended |
|---|---|---|---|
| fanin | 0.48–0.51 s (0.31 s) | 3.2M | 2.0M |
| workerpool | 0.13 s (0.08 s) | 800k | 715k |

## Design
No language change; the runtime design is recorded in 0017
("Implementation") when implemented. Decisions taken in the 2026-11-16
planning session:
- a lock word per channel; channel wait queues and buffers are protected by it; wakeups go through the M25 run queues;
- `select` locks its channels in address order (duplicates once), as Go does;
- the contended lock path spins briefly, then sleeps on a futex;
- `-sched=threads` keeps its pthread-based implementation unless the same lock word works there unchanged.

## Constraints
- Every concurrency fixture passes on both runtimes, under ASan/UBSan and TSan, with `GBC_MAXPROCS` = 1, 2, 3, 4 and 8, repeated (as M25).
- Deadlock detection keeps reporting the deadlock fixtures; no lost wakeups (stress fixtures).
- `TestNoGCDependencies` green.

## Out of scope
Lock-free channel fast paths; preemption.

## Acceptance (milestone)
- 8 workers, best of 3, `-release`: `fanin` ≤ 0.40 s and `workerpool` ≤ 0.108 s (20% better than M25); no other M25-table benchmark more than 5% slower. Results recorded with date and commit.
- `make check`, `make sanitize`, `make tsan` green; `TestSchedStress` green on 1, 2 and 8 workers.
- 0017 updated (channel locking, lock order, unresolved questions) and docs/limitations.md revised.

## Tasks
In `M30-channel-locks.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
