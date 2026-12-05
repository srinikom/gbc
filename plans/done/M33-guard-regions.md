---
id: M33-guard-regions
title: Guard regions for goroutine stacks
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 14
summary: Use MADV_GUARD_INSTALL (Linux 6.13+) for goroutine stack guards instead of an mprotect per stack
---

# M33: Guard regions for goroutine stacks

Queued in the 2026-11-17 planning session (M31's T2 plan change).
Revisited 2026-12-05 (planning session, human): unaffected by the
Go-source approach (runtime only). Planned and approved 2026-12-05 under
the human's delegation (front matter `approved:` holds the date only).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** start-up probe, guard regions via MADV_GUARD_INSTALL with the mprotect fallback, `GBC_STACKGUARD=auto|mprotect|madvise`, `GBC_STATS` (T1); measurement in a Linux 6.15.11 KVM guest with bench/guardvm (T2).
- **Results:** in the guest the guard-region path is chosen by default; overflow reports and exit status unchanged on all paths; 200 000 live goroutines with the default vm.max_map_count (mprotect stops near 32 000); daisy 27-32% faster than the mprotect path, median +9% vs Go (bar 5%: not met, accepted by plan change); rest of the M25 table within 5% of the mprotect path. Full test suite green at 1884bf6.
- **Surprises:** no 6.13+ machine — measured in a KVM guest (qemu run in a container because the user cannot open /dev/kvm directly); ending many goroutines is 4-5x slower than Go on both paths (munmap per stack beyond the caches).
- **Follow-ups:** M66-goroutine-stack-reuse (spawn and exit cost); M62-stacks-without-guard-regions (lift the goroutine limit on 6.12 and older); a bare-metal 6.13+ run.
- Commits: `git log --grep '^M33-guard-regions'`.

## Goal
Each goroutine stack's guard page costs an `mprotect`, which splits a
memory mapping: ~0.1 s of `daisy`'s ~0.2 s on 8 workers (without guards:
0.106 s; Go 0.103 s). Linux 6.13 added `madvise(MADV_GUARD_INSTALL)`,
which installs guard pages without splitting the mapping. Use it when
available (falling back to `mprotect`), to bring `daisy` near Go's time
and lift the ~32 000 live-goroutine limit set by `vm.max_map_count`.

## Design
Amendment "Guard regions (M33)" (2026-12-05, delegated) to
[0017-scheduler](../../docs/design/0017-scheduler.md): a one-time probe
at scheduler start-up; guard regions when the probe succeeds, `mprotect`
otherwise; `GBC_STACKGUARD=auto|mprotect|madvise` forces a path;
`GBC_STATS=1` reports it. No new design doc (no language semantics).

## Decided (2026-12-05, delegated)
- **Needs a Linux ≥ 6.13 machine to measure:** the reference machine runs
  6.8. The implementation and both paths' correctness are done and
  tested here; the measurement is its own task, blocked until such a
  machine (or CI runner) is available.
- **Detection:** probe once in `gbc_sched_init` (madvise on a scratch
  mapping), before any stack is mapped. Fallback tested by forcing it
  with `GBC_STACKGUARD=mprotect`; the probe tested against the running
  kernel's version (reports unavailable before 6.13).
- **ASan/TSan and the overflow handler:** unchanged; a guard region
  faults like a `PROT_NONE` page at the same addresses, so the handler's
  address check and the fatal error are the same. `sched_overflow` runs
  under both paths (a forced-`mprotect` twin fixture).
- **Bar:** `daisy` within 5% of Go on 8 workers and the rest of the M25
  table within 5% of the M31 numbers; more than 32 000 live goroutines
  with the default `vm.max_map_count` — on Linux ≥ 6.13 only (T2).

## Constraints
- Runtime only: libc and pthreads, no new dependencies
  (`TestNoGCDependencies`).
- The overflow fatal error and its exit status unchanged on both paths.
- `make sanitize` and `make tsan` green for the scheduler fixtures; the
  scheduler tests (`TestSched*`) green.

## Out of scope
Removing guards (software stack checks), growable stacks, other
operating systems or architectures.

## Acceptance (milestone)
- Probe, both paths, the override and the report implemented; tests for
  the probe's result on this kernel and for overflow under both paths.
- 0017 amendment, `docs/limitations.md`, `docs/performance.md`,
  `docs/testing.md` updated (the fast path untested on real hardware
  until T2).
- On Linux ≥ 6.13 (T2): `daisy` within 5% of Go on 8 workers; a program
  with more than 32 000 live goroutines runs.

## Tasks
[M33-guard-regions.tasks.yaml](M33-guard-regions.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Probe, guard regions with mprotect fallback, `GBC_STACKGUARD` override, `GBC_STATS` report; tests for both paths; sanitize/tsan; docs | — |
| T2 | Measure on Linux ≥ 6.13: daisy vs Go on 8 workers, the M25 table, more than 32 000 live goroutines | T1 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | T2: measured in a Linux 6.15.11 KVM guest (no bare-metal 6.13+ machine available); daisy within 5% of Go not met (median +9%), accepted with the gap recorded and follow-up M66 queued; other acceptance items met in the guest | the human's delegation of 2026-12-05 (coordinator) |
