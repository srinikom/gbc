# Progress: M25-scheduler-scaling

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1-T4 done; T5 **blocked** (docs done in 6cb4dba; the performance bar is not fully met).
- **Next action:** a planning session decides the T5 plan change request below (and the per-channel locks request from T4). Until then M25 has no ready task.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): per-channel locks are measure-gated: only via a plan change request backed by T4's profiles.
- 2026-11-16 (planning, human): bar on 8 workers: spawn ≤ 0.5 s (beat Go), daisy ≤ 0.2 s, pingpong ≤ Go, others no slower than M15.
- 2026-11-16 (planning): no new design doc: the run-queue design is 0017's accepted one (step M15.2); 0017 is updated at T5.

- 2026-11-16 (T1): the scheduler lock is no longer handed from goroutine to goroutine across a switch. Work that must wait until the switched-out stack is saved is a post-switch action run by the resumed context (`GBC_POST_UNLOCK`, `_PUT`, `_FREE`); `gbc_park` now releases the lock on return (both runtimes).
- 2026-11-16 (T1): run queues follow Go (256-entry ring, runnext, steal half, runnext stolen only after GBC_STEAL_NS while its worker runs); a global queue, the idle list and the goroutine cache share `gbc_qmu` (lock order: gbc_sched_mu, then gbc_qmu). At most half the active workers spin; a worker dropping its P rechecks the queues and wakes a spinner.
- 2026-11-16 (T1): `gbc_nblocked` changes only under gbc_sched_mu (park: locked add; ready: plain store); park and exit read the other counter after a locked instruction (x86-64 total store order), so deadlock detection sees consistent pairs without a global lock at exit.
- 2026-11-16 (T1): due timers are not run in `gbc_schedule` before the switch (a short sleep could ready the goroutine still on the stack: crash under 8 workers) but after it, in the post-switch action.

- 2026-11-16 (T2): WaitGroup state packs the count and a waiter bit in one word (Go's layout) because the WaitGroup lives on the waiter's stack: a first version with separate count and waiter fields let the last Done read the waiter field after Wait had returned on its fast path (use after scope); found in review before it ran.
- 2026-11-16 (T2): timers have their own lock (gbc_tmu); lock order is gbc_sched_mu or gbc_tmu, then gbc_qmu, never sched and tmu together.

- 2026-11-16 (T3, human to confirm): one spinning worker at a time instead of the plan's "at most P/2" (within that bound for P >= 2). Measured: P/2 spinners made mutexcount 3x slower (woken waiters migrated at once and contended); one spinner: mutexcount 0.11 s, spawn 0.48-0.57 s, workerpool 0.135 s on 8 workers.
- 2026-11-16 (T3): mutex/rwmutex wait queues use a per-mutex lock word with the user-space scheduler only; -sched=threads keeps the global pthread mutex (plan: threads unchanged).

## Proposed AGENTS.md changes  (human reviews, then edits)
- bench/AGENTS.md or testing.md: "a new bench/go/<name>.go twin needs an expected outcome in TestTranslateCorpus" (the test already enforces it; a note would save a red make check).

## Plan change requests
- 2026-11-16 (T5, open): **M25 performance bar**. Options for the planning session: (a) accept the measured numbers (spawn ~0.5 s beats Go's 0.77-1.0 s; daisy 0.21 s is kernel-bound, two system calls and a page fault per goroutine stack; atomiccount does not schedule in its loop and was as noisy before M25) and close M25 with them recorded; (b) keep T5 open for a stack-allocation task (chunked mapping reaches daisy 0.19 s, but its mutexcount regression must be understood first, ideally with perf, which needs kernel.perf_event_paranoid <= 2 on this machine); (c) change the bar to a median of 5 instead of best of 3 for the noisy benchmarks.
- 2026-11-16 (T4, open): **per-channel locks**. The scheduler lock (gbc_sched_mu) is still the top contention point on channel paths after T1-T3: every send/receive takes it once; fanin on 8 workers 3.2M acquisitions, 2.0M contended (0.516 s vs Go 0.309 s); workerpool 800k acquisitions, 715k contended (0.133 s vs Go 0.083 s); the run-queue lock is negligible (11k / 36 contended). Proposal: a lock word per channel (select locks its channels in address order, as Go does); WaitGroup waiters keep gbc_sched_mu (rare since T2). Expected effect: programs using several channels (workerpool: jobs and results) split their contention; a single hot channel (fanin) would not improve from this alone (its lock is the same lock in Go), so fanin's gap would need a separate look at the contended lock path (spin then futex). Cost: select with N channels takes N locks; deadlock detection already uses atomic counters. Not implemented (plan: measure-gated).

## Blockers
- T5 bar (8 workers, best of 3): spawn 0.496-0.598 s (bar 0.5, met in 1 of 3 sets), daisy 0.204-0.208 s (bar 0.2), atomiccount 0.505-0.590 s (bar 0.561; same spread before M25). Tried in T5: (1) a cheaper full barrier (locked add instead of mfence): no change; (2) a separate lock for the goroutine cache: contention 22k -> 4k, no change in time; (3) spin 10/50/200 us and runnext steal delay 3/20 us: spawn 0.46-0.52, no setting meets every bar; (4) mapping stacks in 8 MiB chunks (one mmap per chunk, one mprotect per guard): daisy 0.19 s (meets), but mutexcount 0.24-0.43 s instead of 0.09-0.19 s; two attempts to explain it (structure layout, stack colouring) changed nothing, so it was reverted (AGENTS.md: stop after 2 attempts).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Read 0017: the shipped scheduler uses one global FIFO plus runnext under one futex lock (also guarding channels, timers and contended mutexes); per-worker queues were deferred until measured, and spawn on 8 workers is the measured bottleneck.
- Wrote the plan and five tasks; approved.

### Session 2: 2026-11-16, implementation (T1)
Baseline before T1 (this machine, 8 CPUs, best of 3, seconds):

| bench | 1 worker | 2 workers | 8 workers |
|---|---|---|---|
| spawn | 0.174 | 0.453 | 1.272 |
| daisy | 0.186 | 0.200 | 0.214 |
| pingpong | 0.024 | 0.030 | 0.029 |
| workerpool | 0.136 | 0.099 | 0.151 |
| mutexcount | 0.076 | 0.469 | 0.164 |
| atomiccount | 0.116 | 0.290 | 0.524 |
| parsum | 0.189 | 0.126 | 0.082 |

Go: spawn 0.771, daisy 0.100, pingpong 0.122.

After T1 (a7e6044):

| bench | 1 worker | 2 workers | 8 workers |
|---|---|---|---|
| spawn | 0.244 | 0.589 | 0.623 |
| daisy | 0.192 | 0.207 | 0.208 |
| pingpong | 0.031 | 0.047 | 0.047 |
| workerpool | 0.136 | 0.101 | 0.155 |
| mutexcount | 0.076 | 0.358 | 0.415 |
| atomiccount | 0.117 | 0.314 | 0.609 |
| parsum | 0.189 | 0.125 | 0.083 |

- spawn on 8 workers halves; the rest of its cost is the WaitGroup under gbc_sched_mu at every start and exit (T2).
- pingpong is ~10 ms slower (1 worker too): the runnext exchange/CAS and the counters are locked instructions where the old code used plain stores under the lock; still 2.5x faster than Go.
- mutexcount and atomiccount are noisy on both versions (5 runs each, old: mutexcount 0.14-0.28 s on 8 workers, new 0.19-0.52 s; atomiccount 0.50-0.63 vs 0.51-0.62). mutexcount's contended path is T3.
- First version crashed with 8 workers (timers readied the sleeping goroutine before its switch); a spinner that found work woke the next only when its own queue had more, which serialized parsum (0.12 s); both fixed before the commit.
- Fixed the pre-existing intermittent LSan report in conc_abort/conc_goroutine_panic (main's stack registered as a root at scheduler start).

### Session 3: 2026-11-16, implementation (T2)
- WaitGroup atomic (count << 1 | waiter), timers on gbc_tmu, P count by CAS (lock-free exitsyscall), -DGBC_LOCKSTATS debug counters.
- spawn (8 workers) 0.538 s; gbc_sched_mu acquisitions on spawn: 3 per round of 1000 goroutines (was 2 per goroutine). Remaining gbc_qmu traffic is batched (0.09-0.19 per goroutine).

### Session 4: 2026-11-16, implementation (T3)
- Per-mutex wait-queue locks (`gbc_park_on`, `m->postmu`); one spinner.
- Experiments: readying mutex waiters onto the stealable ring instead of runnext: 0.81-0.98 s (worse, reverted); one spinner: 0.09-0.20 s.
- Bench after T3 (8 workers, best of 3): spawn 0.570, daisy 0.211, pingpong 0.052, workerpool 0.135, mutexcount 0.114, atomiccount 0.518, parsum 0.083.

### Session 5: 2026-11-16, implementation (T4)
- fanin benchmark + Go twin; lock profiles of fanin/workerpool/pingpong recorded in docs/performance.md; plan change request for per-channel locks filed.
- Mistake: committed c3114de and its evidence while make check was red (a new bench/go twin needs an entry in TestTranslateCorpus); the shell chain did not stop on the failed check. Fixed in b93c16b; evidence corrected. Commits are now gated on make check's exit status.

### Session 6: 2026-11-16, implementation (T5)
- Docs updated (0017, limitations, gbc_vs_go, performance) in 6cb4dba.
- Bar not fully met; four tuning experiments recorded under Blockers; the chunked-stack change was reverted after two failed attempts to explain its mutexcount regression. T5 set to blocked; plan change request filed.
