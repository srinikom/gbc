# Progress: M25-scheduler-scaling

## Current State  (rewritten each session)
- **Session:** 2026-11-16, planning session: plan approved; no task started.
- **Next action:** T1 (per-worker run queues). Record the current spawn/daisy numbers on this machine first as the baseline.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): per-channel locks are measure-gated: only via a plan change request backed by T4's profiles.
- 2026-11-16 (planning, human): bar on 8 workers: spawn ≤ 0.5 s (beat Go), daisy ≤ 0.2 s, pingpong ≤ Go, others no slower than M15.
- 2026-11-16 (planning): no new design doc: the run-queue design is 0017's accepted one (step M15.2); 0017 is updated at T5.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Read 0017: the shipped scheduler uses one global FIFO plus runnext under one futex lock (also guarding channels, timers and contended mutexes); per-worker queues were deferred until measured, and spawn on 8 workers is the measured bottleneck.
- Wrote the plan and five tasks; approved.
