# Progress: M66-goroutine-stack-reuse

## Current State  (rewritten each session)
T1 done 2026-12-10 (lane d): bench/goexit.go, the GBC_STATS stacks line,
baselines below. Next ready task: T2 (cold tier, batched MADV_DONTNEED).
Guest runs: `GUEST=bench/guardvm/m66.sh DOCKER_KVM=1 bench/guardvm/run.sh
<vmlinuz-6.15.11>` (the mainline kernel extracted as in M33).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0085 decision 1 (A): surplus stacks stay mapped with their guard on a cold list; address space returned only at exit; memory released with `MADV_DONTNEED`; whole-chunk unmapping is the fallback by plan change.
- 2026-12-09 (planning, delegated): 0085 decision 2: per-worker release lists flushed at 64 stacks, before idling and at exit, ranges merged by address, no background thread; `MADV_FREE` measured only.
- 2026-12-09 (planning, delegated): 0085 decision 3: (a) vectored `process_madvise` guard install per chunk behind a probe, (b) top-page prefault as a measured variant, each kept only if `daisy` gains at least 3% in the guest; otherwise (c) the floor, by plan change.
- 2026-12-09 (planning, delegated): bars as ratios to Go (median of at least 3 interleaved rounds): goexit and manyg 100000 <= 1.25x, daisy (guest) <= 1.05x, rest of the M25 table within 5% of the T1 baseline ratio, goexit RSS <= 1.05x baseline.
- 2026-12-09 (planning, delegated): LSan root regions only for live stacks (unregistered while cached).

- 2026-12-10 (T1): baseline, GBC/Go ratio of medians per round (tm.go, 30 runs per variant, 3 rounds, 8 workers). Host (6.8, mprotect; load 10-66 from other lanes, so the host ranges are wide): goexit 6.72 (6.37-7.85), daisy 1.62 (1.48-1.70), spawn 0.87 (0.72-0.88), pingpong 0.34 (0.32-0.39), workerpool 0.82 (0.80-1.03), mutexcount 0.83 (0.53-1.38), atomiccount 0.99 (0.97-1.03), parsum 0.96 (0.95-1.07), fanin 0.78 (0.65-0.96). Guest (6.15.11, madvise): goexit 9.90 (9.08-10.38), manyg100k 4.91 (4.90-5.04), daisy 0.74 (0.71-0.76), spawn 0.93 (0.88-0.93), pingpong 0.35 (0.33-0.36), workerpool 1.11 (1.10-1.13), mutexcount 0.57 (0.57-0.61), atomiccount 0.95 (0.94-0.96), parsum 0.93 (0.91-0.96), fanin 0.66 (0.65-0.68).
- 2026-12-10 (T1): strace -f -c of goexit on the host: 86 600 munmap (32.8% of system-call time; futex idle waits 62.9%), 87 906 mprotect, 2 955 mmap. goexit max RSS (host, median of 5): 145 140 KB. Stacks line: goexit new=87 886 warm=2 114 (host and guest), manyg 100000 new=100 001.
- 2026-12-10 (T1): daisy in the guest is now 0.74x Go (M33 measured ~1.09x in 2026-12-05); M25 changes since then or the guest's load; T3's 1.05 bar is already met by the baseline.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0085 accepted, tasks written.

- 2026-12-10 (lane d, T1): goexit benchmark, stacks line, TestSchedStackGuard check; bench/guardvm/run.sh GUEST= and m66.sh; baselines host and guest; sanitize/tsan for sched_/conc_ fixtures ok.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
