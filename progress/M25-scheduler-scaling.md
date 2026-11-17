# Progress: M25-scheduler-scaling

## Current State  (rewritten each session)
- **Closed 2026-11-16** (planning session, close-out): measured numbers accepted (plan change), plan moved to `plans/done/`, retrospective in the plan; follow-ups queued as M30 (channel locks) and M31 (goroutine stacks).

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
- 2026-11-16 (close-out, human): the T3 "one spinning worker" decision is confirmed; T5 bar: measured numbers accepted; per-channel locks queued as M30; stack allocation queued as M31; the proposed AGENTS.md note replaced by a clearer TestTranslateCorpus message (maintenance).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (declined at close-out, replaced by a clearer test message) bench/AGENTS.md or testing.md: "a new bench/go/<name>.go twin needs an expected outcome in TestTranslateCorpus" (the test already enforces it; a note would save a red make check).

## Plan change requests
- 2026-11-16 (T5, approved at close-out: option a): **M25 performance bar**. Options for the planning session: (a) accept the measured numbers (spawn ~0.5 s beats Go's 0.77-1.0 s; daisy 0.21 s is kernel-bound, two system calls and a page fault per goroutine stack; atomiccount does not schedule in its loop and was as noisy before M25) and close M25 with them recorded; (b) keep T5 open for a stack-allocation task (chunked mapping reaches daisy 0.19 s, but its mutexcount regression must be understood first, ideally with perf, which needs kernel.perf_event_paranoid <= 2 on this machine); (c) change the bar to a median of 5 instead of best of 3 for the noisy benchmarks.
- 2026-11-16 (T4, decided at close-out: queued as M30): **per-channel locks**. The scheduler lock (gbc_sched_mu) is still the top contention point on channel paths after T1-T3: every send/receive takes it once; fanin on 8 workers 3.2M acquisitions, 2.0M contended (0.516 s vs Go 0.309 s); workerpool 800k acquisitions, 715k contended (0.133 s vs Go 0.083 s); the run-queue lock is negligible (11k / 36 contended). Proposal: a lock word per channel (select locks its channels in address order, as Go does); WaitGroup waiters keep gbc_sched_mu (rare since T2). Expected effect: programs using several channels (workerpool: jobs and results) split their contention; a single hot channel (fanin) would not improve from this alone (its lock is the same lock in Go), so fanin's gap would need a separate look at the contended lock path (spin then futex). Cost: select with N channels takes N locks; deadlock detection already uses atomic counters. Not implemented (plan: measure-gated).

## Blockers
- (resolved at close-out by the plan change) T5 bar (8 workers, best of 3): spawn 0.496-0.598 s (bar 0.5, met in 1 of 3 sets), daisy 0.204-0.208 s (bar 0.2), atomiccount 0.505-0.590 s (bar 0.561; same spread before M25). Tried in T5: (1) a cheaper full barrier (locked add instead of mfence): no change; (2) a separate lock for the goroutine cache: contention 22k -> 4k, no change in time; (3) spin 10/50/200 us and runnext steal delay 3/20 us: spawn 0.46-0.52, no setting meets every bar; (4) mapping stacks in 8 MiB chunks (one mmap per chunk, one mprotect per guard): daisy 0.19 s (meets), but mutexcount 0.24-0.43 s instead of 0.09-0.19 s; two attempts to explain it (structure layout, stack colouring) changed nothing, so it was reverted (AGENTS.md: stop after 2 attempts).

## Log  (compacted at close-out, 2026-11-16)
- 6 sessions on 2026-11-16: planning, one implementation session per task (T5 blocked on the bar), close-out. Per-task details: the evidence in `plans/done/M25-scheduler-scaling.tasks.yaml`, the Blockers above and the commits in the plan's retrospective.
