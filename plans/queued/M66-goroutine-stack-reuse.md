---
id: M66-goroutine-stack-reuse
title: Cheaper goroutine stack setup and teardown
status: queued
priority: 58
summary: Close daisy's remaining gap to Go on guard regions and make ending many goroutines as fast as Go by reusing stacks instead of unmapping them
---

# M66: Cheaper goroutine stack setup and teardown

Queued 2026-12-05 as M33's follow-up (M33 T2 plan change, approved under
the human's delegation). Not planned yet.

## Goal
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

## Candidate approaches (planning)
- Keep surplus stacks mapped and release their memory with
  `madvise(MADV_DONTNEED)` (0017 leaves cache sizes "to measurement"),
  with a bound on retained address space.
- Larger or adaptive caches; batch unmapping off the exiting goroutine's
  path.
- Carve stacks from large arenas so one `madvise(MADV_GUARD_INSTALL)`
  covers several guards (6.13+ only).

## Constraints
Overflow detection unchanged on every path; `make sanitize` and
`make tsan` green for the scheduler fixtures; measured with
`bench/run.sh` on the host and `bench/guardvm/run.sh` in a 6.13+ guest.
