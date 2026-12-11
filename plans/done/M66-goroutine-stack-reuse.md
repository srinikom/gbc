---
id: M66-goroutine-stack-reuse
title: Cheaper goroutine stack setup and teardown
status: done
priority: 70
approved: 2026-12-09
shipped: 2026-12-11
approval: delegated by the human (2026-12-09); no soundness decisions (runtime only, overflow detection unchanged)
summary: Close daisy's remaining gap to Go on guard regions and make ending many goroutines as fast as Go by reusing stacks instead of unmapping them
---

# M66: Cheaper goroutine stack setup and teardown

Queued 2026-12-05 as M33's follow-up (M33 T2 plan change, approved under
the human's delegation). Approved 2026-12-09 under the human's
delegation (design 0085), on main 3ac64a40.

## Retrospective
Closed 2026-12-11 (close-out under the human's delegation, by the
coordinator).
- **Shipped:** the `goexit` benchmark, the `GBC_STATS` stacks line and
  host and guest baselines (T1, 8eefdc1e); surplus stacks kept mapped
  with their guard on a cold list, memory released by batched
  `MADV_DONTNEED`, LSan roots for live stacks only, overflow fixtures
  on recycled stacks (T2, 2f7e6b44); on Linux 6.13+ a vectored
  `process_madvise` guard install per chunk behind a probe, and the
  top-page prefault (T3, a1ffd3f7). Design 0085.
- **Results:** goexit 9.90x -> 2.69x Go in the 6.15 guest, manyg
  100000 4.91x -> 1.32x; `munmap` per run 86 600 -> 13 on the host;
  daisy 0.89x Go in the guest (2 vCPUs). The 1.25x bars for goexit
  and manyg were not met: the measured floor is accepted (Plan
  changes). Rest of the M25 table within noise; overflow detection
  unchanged on every path.
- **Surprises:** daisy was already under the 1.05x bar at the T1
  baseline (0.74x; M33 had measured 1.09x); no exit-time drain existed
  for 0085 to batch into; `MADV_FREE` gained 16% on goexit but kept
  RSS at its peak and lost on manyg (dropped). Host measurements under
  four lanes' load (40-66) were too noisy for bars; T3 ran on 2 vCPUs.
- **Lesson:** set performance bars after the baseline is measured on
  the machine that will check them: daisy's bar was already met by
  the baseline, and goexit's 1.25x was set before the costs left after
  the fix (first-touch faults of released stacks) were known.
- **Follow-ups (not queued):** a larger warm tier with a resident-memory
  budget, `MADV_FREE`, re-measuring goexit on a quiet host.
- Full check green at 7189c5cf (coordinator batch run 2026-12-11);
  per-task sanitize/tsan of the scheduler fixtures in the tasks'
  evidence.
- Commits: `git log --grep '^M66'`.

## Goal
Bars are ratios to Go (median of at least 3 interleaved rounds; the
machine is noisy): exit, `goexit` and `manyg 100000` within 1.25x Go;
spawn, `daisy` within 1.05x Go in the 6.13+ guest, or the measured
floor recorded by plan change. Recycled stacks reuse their guard instead
of installing a new one (this also removes the guard `mprotect` for
recycled stacks on Linux 6.8).

Two costs found measuring M33 (docs/performance.md "Stack guard
regions"; progress/M33-guard-regions.md):
- **Spawn:** with guard regions (Linux 6.13+, measured in a 6.15 KVM
  guest) `daisy` is still ~9% slower than Go on 8 workers (median of 6
  rounds); what remains per new goroutine is one `madvise` and the first
  page fault on its 256 KiB stack.
- **Exit:** ending many goroutines is 4–5× slower than Go on both guard
  paths (30 000: 0.6–0.8 s vs 0.15 s; 100 000: 2.3 s vs 0.5 s): once the
  stack caches are full (64 per worker, 1 024 global) each exiting
  goroutine unmaps its stack (28 720 `munmap`, 61% of syscall time).

## Approach
Design: [0085](../../docs/design/0085-goroutine-stack-reuse.md)
(runtime only; 0017 "Stacks" gets a pointer). Keep surplus stacks with
their guards, release their memory with batched `MADV_DONTNEED`, never
unmap during the run (0085 decisions 1-2). "Larger or adaptive caches"
is rejected (resident memory grows with the burst). "One `madvise`
covering several guards" is impossible as a single range (guards are
not contiguous); its working form is a vectored `process_madvise` per
chunk (0085 decision 3, probe-gated, T3).

## Out of scope
The ~32 000 live-goroutine cap before Linux 6.13 (M62); smaller or
growable stacks; a retained-address-space knob.

## Constraints
Overflow detection unchanged on every path; `make sanitize` and
`make tsan` green for the scheduler fixtures; measured with
`bench/run.sh` on the host and `bench/guardvm/run.sh` in a 6.13+ guest.
A recycled stack's guard is never removed or moved while the stack can
run; LSan roots cover live goroutines only.

## Decided (delegated, 2026-12-09)
- Surplus stacks stay mapped with their guard (cold tier); address space
  is returned only at exit, bounded by the live-goroutine high-water
  mark; resident memory released with `MADV_DONTNEED` (0085 decision 1).
- Release batched per worker (64 stacks, before idling, at exit), merged
  by address, no background thread (0085 decision 2); `MADV_FREE`
  measured as a variant only.
- Spawn on 6.13+: (a) vectored guard install per chunk behind a probe,
  (b) top-page prefault as a measured variant, each kept only if `daisy`
  gains at least 3% in the guest; otherwise (c), the floor, by plan
  change (0085 decision 3).
- LSan root regions unregistered while a stack is cached (0085 §4).
- Bars are ratios to Go, median of at least 3 interleaved rounds
  (`bench/guardvm/tm.go`, 30 runs per variant), host and guest.
- New benchmark `goexit` (30 000 goroutines, under the 6.8 cap, so
  `bench/run.sh` can run it everywhere).
- No question for the human: overflow detection is unchanged on every
  path.

## Tasks
[M66-goroutine-stack-reuse.tasks.yaml](M66-goroutine-stack-reuse.tasks.yaml).

| ID | Task | Deps |
|----|------|------|
| T1 | `bench/goexit.go`, `GBC_STATS` stacks line, baseline GBC/Go ratios on the host and in the 6.13+ guest | — |
| T2 | Keep surplus stacks (cold tier, guard kept), batched `MADV_DONTNEED`, reuse before carving, LSan roots for live stacks only; overflow-on-recycled-stack fixtures; exit bars | T1 |
| T3 | Vectored guard install per chunk on 6.13+, prefault variant; each kept only if `daisy` gains at least 3% in the guest (0085 d3) | T2 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-11 | T2's request: the goexit and manyg 100000 bars (1.25x Go) are replaced by the floor measured after T2 (T3 changed goexit by -2.5%): guest goexit 2.69x (2.57-3.46), manyg 100000 1.32x (1.29-1.56), host goexit 3.53x under load; what remains is recorded in docs/performance.md "Goroutine stack reuse"; further options (warm tier with a memory budget, `MADV_FREE`, a quiet-host re-measure) left to a later plan | planning, delegated (coordinator, 2026-12-11) |

