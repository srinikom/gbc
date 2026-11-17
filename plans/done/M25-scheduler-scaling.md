---
id: M25-scheduler-scaling
title: Scheduler scaling
status: done
approved: 2026-11-16
shipped: 2026-11-16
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
- 8 workers, best of 3: `spawn` ≤ 0.5 s; `daisy` ≤ 0.2 s (both revised at close-out: see Plan changes); `pingpong` ≤ Go; `workerpool`, `mutexcount`, `atomiccount`, `parsum` no slower than the M15 numbers in docs/performance.md (10% noise allowance). Results recorded with date and commit.
- `make check`, `make sanitize` and `make tsan` green on the concurrency fixtures; `TestSchedStress` green on 1, 2 and 8 workers.
- 0017 updated (run queues, scheduler lock, unresolved questions) and [docs/limitations.md](../../docs/limitations.md) scheduler entry revised.

## Tasks
In `M25-scheduler-scaling.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-11-16 | Performance bar: the measured T5 numbers are accepted as the result (spawn 0.496–0.598 s beats Go's 0.77–1.0 s, the bar's intent; daisy 0.204–0.208 s, kernel-bound stack setup; atomiccount 0.505–0.590 s, noise as before M25). T5 acceptance 1 reads "meet the plan's acceptance as revised by this change". Goroutine stack allocation queued as M31. | human (close-out planning session) |
| 2026-11-16 | T4's per-channel locks request: not implemented in M25; queued as M30 with T4's numbers. | human (close-out planning session) |

---
## Retrospective
- **Shipped:** per-worker run queues with `runnext` and steal-half work stealing, a separately locked global queue, one spinning worker, deadlock detection from atomic counters (T1); WaitGroups and timers off the scheduler lock, no global-lock acquisition per goroutine start or exit (T2); per-mutex wait queues for `mutex[T]`/`rwmutex[T]` on the user-space scheduler (T3); the `fanin` benchmark and channel-contention profiles (T4); 0017, limitations and gbc_vs_go updated (T5).
- **Results (8 workers, best of 3):** spawn 1.27 s → 0.50–0.60 s (Go 0.77–1.0 s); mutexcount 0.34 → 0.13 s (Go 0.52 s); pingpong 0.05 s (Go 0.14 s); workerpool, parsum unchanged and within the bar; daisy 0.21 s (Go 0.10 s) and atomiccount unchanged. The bar was accepted as measured (Plan changes).
- **Surprises:** handing the scheduler lock across a context switch had to be replaced by post-switch actions; due timers run before the switch could ready the goroutine still on the stack (crash on 8 workers); a WaitGroup on the waiter's stack forced Go's packed state word (use-after-scope found in review); half the workers spinning made mutexcount 3× slower; mapping stacks in chunks fixed daisy but slowed mutexcount 2–4× for reasons two attempts could not find (reverted). A pre-existing intermittent LeakSanitizer report was traced to the main goroutine's stack not being an LSan root mid-switch and fixed. T4's evidence commit wrongly claimed `make check` green (fanin's Go twin lacked a corpus expectation); fixed in b93c16b.
- **Follow-ups:** M30 per-channel locks (the scheduler lock is still the top contention point on channel paths: fanin 0.48–0.51 s vs Go 0.31 s); M31 goroutine stack allocation (daisy).
- **Decision confirmed at close-out (2026-11-16):** one spinning worker instead of "at most P/2".
- **Lesson promoted:** TestTranslateCorpus names the missing expectation for a new `bench/go` twin (maintenance fix), instead of a prose rule.
- Commits: `a7e6044`, `4d7dff3`, `567f84f`, `c3114de` + `b93c16b`, `6cb4dba`.

