# Progress: M30-channel-locks

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 (3539fa8) and T2 done.
- **Next action:** T3 (tune the contended path on fanin and workerpool). `-release` (M26 T5) does not exist yet: measure with the equivalent one-file build (`gbc emit-c` + `cc -O2`) and say so.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): a lock word per channel, select locks in address order, spin then futex on contention; bar fanin <= 0.40 s, workerpool <= 0.108 s, others within 5%.
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): select's address-order locking landed in T1, not T2: once channels have their own locks a select must hold all of its channels' locks, so T1 could not keep the old select. T2 added the stress fixture and its verification.
- 2026-11-16 (T1): a parked select is claimed by a CAS on g.seldone (Go's selectDone) instead of the waker unlinking the sibling sudogs (those sit in queues under other channels' locks); the woken select relocks its channels and unlinks the rest.
- 2026-11-16 (T1): the contended lock path already spins (400 pauses) and then sleeps on a futex (M25's gbc_mu_slow); channel locks reuse it. T3 tunes it.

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
- Repeated stress exposed a pre-existing false deadlock report (separate live/parked counters), fixed in 78ca491 (`fix:`; progress/maintenance.md).
- T2: run/sched_select_stress (gocompat); it caught a use-after-return in the lock release (fixed before commit).

