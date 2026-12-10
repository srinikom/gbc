# Progress: M66-goroutine-stack-reuse

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0085 accepted under the delegation). No task
started. Next ready task: T1 (goexit benchmark, stacks stats line,
baselines on the host and in the 6.13+ guest).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0085 decision 1 (A): surplus stacks stay mapped with their guard on a cold list; address space returned only at exit; memory released with `MADV_DONTNEED`; whole-chunk unmapping is the fallback by plan change.
- 2026-12-09 (planning, delegated): 0085 decision 2: per-worker release lists flushed at 64 stacks, before idling and at exit, ranges merged by address, no background thread; `MADV_FREE` measured only.
- 2026-12-09 (planning, delegated): 0085 decision 3: (a) vectored `process_madvise` guard install per chunk behind a probe, (b) top-page prefault as a measured variant, each kept only if `daisy` gains at least 3% in the guest; otherwise (c) the floor, by plan change.
- 2026-12-09 (planning, delegated): bars as ratios to Go (median of at least 3 interleaved rounds): goexit and manyg 100000 <= 1.25x, daisy (guest) <= 1.05x, rest of the M25 table within 5% of the T1 baseline ratio, goexit RSS <= 1.05x baseline.
- 2026-12-09 (planning, delegated): LSan root regions only for live stacks (unregistered while cached).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0085 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
