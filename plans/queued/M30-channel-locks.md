---
id: M30-channel-locks
title: Channel locks
status: queued
priority: 30
summary: Per-channel locks so channel operations stop contending on the scheduler lock
---

# M30: Channel locks (draft)

Split out of M25 (T4's plan change request) in the 2026-11-16 close-out.

## Goal
Channel send, receive and `select` no longer take the global scheduler
lock (`gbc_sched_mu`). After M25 it is the top contention point on
channel paths. These are the M25 T4 measurements on 8 workers (`-DGBC_LOCKSTATS`):

| Bench | Time (Go) | Lock acquisitions | Contended |
|---|---|---|---|
| fanin | 0.48–0.51 s (0.31 s) | 3.2M | 2.0M |
| workerpool | 0.13 s (0.08 s) | 800k | 715k |

## Open questions (resolve before activating)
- `select` over N channels: lock them in address order, as Go does? Cost for large selects?
- A single hot channel (fanin) gains nothing from per-channel locks alone: also change the contended lock path (spin, then futex)?
- Interaction with deadlock detection (atomic counters since M25) and with `-sched=threads`.
- Performance bar (fanin and workerpool vs Go) and which fixtures prove no lost wakeups.

Tasks are written when this plan is activated, not before.
