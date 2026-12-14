# Progress: M30-channel-locks

## Current State  (rewritten each session)
- **Closed 2026-11-17** (planning session, close-out): one-file-build measurements accepted; closed with pingpong +12% at HEAD (caused by 7507489), maintenance fix for the hot-globals layout to follow; retrospective in the plan; plan moved to `plans/done/`.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): a lock word per channel, select locks in address order, spin then futex on contention; bar fanin <= 0.40 s, workerpool <= 0.108 s, others within 5%.
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): select's address-order locking landed in T1, not T2: once channels have their own locks a select must hold all of its channels' locks, so T1 could not keep the old select. T2 added the stress fixture and its verification.
- 2026-11-16 (T1): a parked select is claimed by a CAS on g.seldone (Go's selectDone) instead of the waker unlinking the sibling sudogs (those sit in queues under other channels' locks); the woken select relocks its channels and unlinks the rest.
- 2026-11-16 (T1): the contended lock path already spins (400 pauses) and then sleeps on a futex (M25's gbc_mu_slow); channel locks reuse it. T3 tunes it.
- 2026-11-16 (T3): channel locks get backoff (`gbc_mu_slow_backoff`); the other futex locks keep M25's loop, because backoff looked slower on mutexcount and that benchmark cannot resolve the difference.
- 2026-11-16 (T3): the lock word is padded to 128 bytes (its own cache line and the adjacent-line prefetch pair); 128 extra bytes per channel.
- 2026-11-16 (after T4): T3's mutexcount "noise" was a real regression from the maintenance fix 1bd055f (a counter on gbc_tnext's cache line), found in M31 T1 with perf stat -r 30 and fixed in 7507489; performance.md and 0017 corrected. The T3 evidence's mutexcount line predates that finding.
- 2026-11-17 (close-out, human): accept the one-file build in place of `-release`; close with pingpong +12% at HEAD and a maintenance fix for the global-variable layout to follow.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed: `f := Show[int]` rejected ("generic function values are not supported"); a generic insertion sort rejected at `s[j], s[j-1] = s[j-1], s[j]` (moves out of a view for a type parameter); perf blocked (`kernel.perf_event_paranoid` = 4).
- Wrote the plan and tasks (and design 0029/0030 for M28/M29); approved by the human.

### Session: 2026-11-16, implementation (T1, T2)
- Per-channel lock, select over sorted locks with multi-lock post-switch release, seldone claim; LOCKSTATS split into a channel/mutex category. Docs: 0017 Implementation, runtime comments, limitations.
- Repeated stress exposed a pre-existing false deadlock report (separate live/parked counters), fixed in 1bd055f (`fix:`; progress/maintenance.md).
- T2: run/sched_select_stress (gocompat); it caught a use-after-return in the lock release (fixed before commit).

### Session: 2026-11-16, implementation (T3, T4)
- T3: per-channel locks alone made fanin slower (1.67 s, false sharing with the buffer indices); padding restored 0.50 s; the spin count did not matter; exponential backoff gave 0.22 s. pingpong +7% came from the inline select-unlock copy, moved out of line. efadf2a.
- T4: performance.md table at 1/2/8 workers vs Go, lock counts; docs; fuzz 120 s clean.

### Session: 2026-11-17, planning (close-out)
- Re-verified on 7306450: make check, make sanitize, make tsan green; perf stat -r 30 (8 workers) against the M25 build: fanin 0.493 -> 0.222 s, workerpool 0.135 -> 0.073 s, mutexcount 0.211 -> 0.195 s, daisy 0.234 -> 0.227 s, spawn 0.543 -> 0.576 s (+-3%, within noise by distribution), atomiccount and parsum equal, pingpong 55.5 -> 62.7 ms. Bisected pingpong: base 55.6, 1097410 60.0, efadf2a 56.7, 7507489 62.7, HEAD 62.7 ms (medians of 30) -> 7507489's layout shift.

