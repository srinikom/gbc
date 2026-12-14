---
id: M30-channel-locks
title: Channel locks
status: done
approved: 2026-11-16
shipped: 2026-11-16
priority: 30
summary: Per-channel locks so channel operations stop contending on the scheduler lock
---

# M30: Channel locks

## Retrospective
- **Shipped:** a lock word per channel for send, receive, close and `len`, parking under it, wakeups through the run queues; `select` locks its channels in address order, parks on all of them, and is claimed by the first waker with a CAS (Go's `selectDone`) (T1); a select stress fixture (T2); the lock word padded to its own cache lines and exponential backoff on the channel locks' contended path (T3); measurements and docs (T4). `-sched=threads` keeps its single pthread mutex.
- **Results (8 workers, one-file build, `perf stat -r 30` at close-out on 7306450):** fanin 0.493 → 0.222 s (bar 0.40; Go 0.23 s); workerpool 0.135 → 0.073 s (bar 0.108; Go 0.09 s); mutexcount 0.211 → 0.195 s; daisy 0.234 → 0.227 s; spawn, parsum, atomiccount within noise; **pingpong 55.6 → 62.7 ms (+12%)**, over the 5% limit. M30's own code was level on pingpong (efadf2a: 56.7 ms); the slowdown came from the later maintenance fix 7507489, whose cache-line padding moved the runtime's other hot globals. Accepted at close-out with a maintenance fix to follow (Plan changes). `make check`, `make sanitize` (whole run corpus) and `make tsan` green; TestSchedStress green on 1, 2, 3, 4 and 8 workers.
- **Surprises:** per-channel locks alone made fanin 3× slower (1.67 s) until the lock word moved off the data's cache lines; the spin count did not matter, backoff did (0.50 → 0.22 s). The first select version read the parked goroutine's lock list after releasing the first lock (use after return, caught by T2's stress fixture before commit). The stress runs exposed a pre-existing false deadlock report (1bd055f); that fix then cost mutexcount 10–20% through a shared cache line, which T3 first recorded as noise; it was found with `perf stat -r 30` in M31 and fixed (7507489), and that fix in turn shifted pingpong.
- **Follow-ups:** maintenance fix: lay out the scheduler's hot globals on cache lines deliberately (pingpong back within 5%); backoff for the other futex locks to be re-measured (0017 Unresolved questions); lock-free channel fast paths stay out of scope.
- **Lessons promoted:** `TestSchedExitPark` and `TestSchedCounterAlone` (maintenance); 0017 records the layout findings. Proposed (M31 progress, for the human): measure noisy benchmarks with `perf stat -r 30` rather than best of 3.
- Commits: `1097410` (T1), `d7f5509` (T2), `efadf2a` (T3), `feddba7` (T4), `7a30e88` (correction); maintenance `1bd055f`, `7507489`.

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
| 2026-11-17 | Acceptance measured with the one-file build (`gbc emit-c` + `gcc -O2`) for both the M25 build and M30, because `-release` (M26 T5) does not exist yet | human (close-out) |
| 2026-11-17 | Closed with pingpong +12% on 8 workers at HEAD (caused by maintenance fix 7507489's layout shift, not by M30's code: level at efadf2a); a maintenance fix laying out the hot scheduler globals follows | human (close-out) |
