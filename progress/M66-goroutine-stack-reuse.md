# Progress: M66-goroutine-stack-reuse

## Current State  (rewritten each session)
**Closed 2026-12-11** (close-out under the human's delegation, by the coordinator): T1 (8eefdc1e), T2 (2f7e6b44), T3 (a1ffd3f7) done; full make check green at 7189c5cf; plan in plans/done/ with a retrospective. T2's plan change request approved: the goexit and manyg 100000 bars are the measured floor (plan's "Plan changes"). Guest runs: `GUEST=bench/guardvm/m66.sh` or `GUEST=bench/guardvm/m66t3.sh` with `DOCKER_KVM=1 SMP=2 bench/guardvm/run.sh <vmlinuz-6.15.11>`.

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0085 decision 1 (A): surplus stacks stay mapped with their guard on a cold list; address space returned only at exit; memory released with `MADV_DONTNEED`; whole-chunk unmapping is the fallback by plan change.
- 2026-12-09 (planning, delegated): 0085 decision 2: per-worker release lists flushed at 64 stacks, before idling and at exit, ranges merged by address, no background thread; `MADV_FREE` measured only.
- 2026-12-09 (planning, delegated): 0085 decision 3: (a) vectored `process_madvise` guard install per chunk behind a probe, (b) top-page prefault as a measured variant, each kept only if `daisy` gains at least 3% in the guest; otherwise (c) the floor, by plan change.
- 2026-12-09 (planning, delegated): bars as ratios to Go (median of at least 3 interleaved rounds): goexit and manyg 100000 <= 1.25x, daisy (guest) <= 1.05x, rest of the M25 table within 5% of the T1 baseline ratio, goexit RSS <= 1.05x baseline.
- 2026-12-09 (planning, delegated): LSan root regions only for live stacks (unregistered while cached).

- 2026-12-10 (T1): baseline, GBC/Go ratio of medians per round (tm.go, 30 runs per variant, 3 rounds, 8 workers). Host (6.8, mprotect; load 10-66 from other lanes, so the host ranges are wide): goexit 6.72 (6.37-7.85), daisy 1.62 (1.48-1.70), spawn 0.87 (0.72-0.88), pingpong 0.34 (0.32-0.39), workerpool 0.82 (0.80-1.03), mutexcount 0.83 (0.53-1.38), atomiccount 0.99 (0.97-1.03), parsum 0.96 (0.95-1.07), fanin 0.78 (0.65-0.96). Guest (6.15.11, madvise): goexit 9.90 (9.08-10.38), manyg100k 4.91 (4.90-5.04), daisy 0.74 (0.71-0.76), spawn 0.93 (0.88-0.93), pingpong 0.35 (0.33-0.36), workerpool 1.11 (1.10-1.13), mutexcount 0.57 (0.57-0.61), atomiccount 0.95 (0.94-0.96), parsum 0.93 (0.91-0.96), fanin 0.66 (0.65-0.68).
- 2026-12-10 (T1): strace -f -c of goexit on the host: 86 600 munmap (32.8% of system-call time; futex idle waits 62.9%), 87 906 mprotect, 2 955 mmap. goexit max RSS (host, median of 5): 145 140 KB. Stacks line: goexit new=87 886 warm=2 114 (host and guest), manyg 100000 new=100 001.
- 2026-12-10 (T1): daisy in the guest is now 0.74x Go (M33 measured ~1.09x in 2026-12-05); M25 changes since then or the guest's load; T3's 1.05 bar is already met by the baseline.
- 2026-12-10 (T2): MADV_FREE measured as the flush variant: goexit guest 2.26x Go vs MADV_DONTNEED 2.69x, host 2.77x vs 3.53x; manyg 100000 guest 1.42x vs 1.32x; RSS stays at the peak with MADV_FREE. Kept MADV_DONTNEED (0085 decision 2: deterministic RSS and zeroed cold stacks; the gain is not large and not uniform); the measurement knob removed.
- 2026-12-10 (T2): no exit-time drain exists in the runtime (0085 §1 assumed one): stacks are unmapped by process exit; release lists are not flushed at exit.
- 2026-12-10 (T2): goexit/manyg bars not met; default taken under the human's delegation of 2026-12-10 (pending review): T2 marked done with the measured ratios recorded and a plan change request (below), as M33 T2 did for its bar.
- 2026-12-10 (T3): probe result: process_madvise(pidfd, MADV_GUARD_INSTALL) on the calling process accepted in the 6.15.11 guest (stackguard=madvise-vectored).
- 2026-12-10 (T3): daisy in the guest, 2 vCPUs/2 workers (CPU budget), 30 runs x 3 rounds, vs one madvise per stack: (a) vectored -6.3% (-13.8%..-4.5%) kept; (a)+(b) -9.5% (-16.6%..-6.1%), (b) over (a) -3.5/-3.4/-1.8% (median -3.4%, at the 3% bar) kept. daisy/Go: per stack 0.985, (a) 0.924, (a)+(b) 0.892 (median); <= 1.05 met. spawn +0.1%, goexit -2.5% (10 runs). Measured on 2 vCPUs, not the 8 of the T1 baseline (coordinator's CPU budget).
- 2026-12-10 (T3): GBC_STACKGUARD=madvise keeps one madvise per stack (for comparison and as an escape hatch); auto picks the vectored install when the probe passes.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0085 accepted, tasks written.

- 2026-12-10 (lane d, T1): goexit benchmark, stacks line, TestSchedStackGuard check; bench/guardvm/run.sh GUEST= and m66.sh; baselines host and guest; sanitize/tsan for sched_/conc_ fixtures ok.
- 2026-12-10 (lane d, T2): cold tier, release lists, LSan roots for live stacks only; fixtures sched_overflow_reuse(_mprotect), sched_stack_reuse; TestSchedStackReuse; guest (8 vCPUs, before the CPU budget) and host measurements; MADV_FREE measured and dropped.
- 2026-12-10 (lane d, T3): vectored guard install per chunk and top-page prefault on 6.13+, probe, stats name madvise-vectored; bench/guardvm/m66t3.sh; guest checks of every guard path incl. overflow on recycled cold stacks; host tests and sanitizers green.
- 2026-12-11: close-out (planning, delegated to the coordinator): full make check green at 7189c5cf (coordinator batch run, cited in every batched task's evidence); retrospective written; plan moved to plans/done/. T2's request approved (measured floor).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- Approved 2026-12-11 (planning, delegated; plan's "Plan changes"): 2026-12-10 (T2): replace the goexit and manyg 100000 bars (1.25x Go) by the measured floor after T2: guest goexit 2.69x (2.57-3.46), manyg 100000 1.32x (1.29-1.56); host goexit 3.53x under load 40-66. What remains (performance.md "Goroutine stack reuse"): round 1's new stacks (guard install, first touch), page faults of recycled cold stacks after MADV_DONTNEED, and on the host idle-worker wake-ups (wall 3.8 s vs 1.2 s CPU). Further options, each a planning question: a larger warm tier with a resident-memory budget (0085 rejected unbounded caches), MADV_FREE (16% on goexit, RSS at peak), or re-measuring on a quiet host.
