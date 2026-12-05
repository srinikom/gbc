---
id: M33-guard-regions
title: Guard regions for goroutine stacks
status: queued
priority: 14
summary: Use MADV_GUARD_INSTALL (Linux 6.13+) for goroutine stack guards instead of an mprotect per stack
---

# M33: Guard regions for goroutine stacks (draft)

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`). Unaffected by the approach (runtime only); last in the queue until a Linux 6.13 machine is available.


Queued in the 2026-11-17 planning session (M31's T2 plan change).

## Goal
Each goroutine stack's guard page costs an `mprotect`, which splits a
memory mapping: ~0.1 s of `daisy`'s ~0.2 s on 8 workers (without guards:
0.106 s; Go 0.103 s). Linux 6.13 added `madvise(MADV_GUARD_INSTALL)`,
which installs guard pages without splitting the mapping. Using it when
available (falling back to `mprotect`) could bring `daisy` near Go's time
and lift the ~32 000 live-goroutine limit set by `vm.max_map_count`.

## Open questions (resolve before activating)
- Needs a machine (or CI runner) with Linux ≥ 6.13 to measure and test;
  the reference machine runs 6.8.
- Detection at start-up (probe once) and the fallback path both tested.
- Interaction with ASan/TSan fiber annotations and the stack-overflow
  fault handler (the guard must still turn overflow into the fatal
  error the fixture checks).
- Bar: daisy vs Go on 8 workers; the M25 table within 5%.

Tasks are written when this plan is activated, not before.
