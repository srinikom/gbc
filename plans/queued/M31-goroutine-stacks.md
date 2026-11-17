---
id: M31-goroutine-stacks
title: Goroutine stack allocation
status: queued
priority: 31
summary: Cheaper goroutine stack setup (daisy is 2x Go) without slowing other programs
---

# M31: Goroutine stack allocation (draft)

Split out of M25 (T5's performance bar) in the 2026-11-16 close-out.

## Goal
Creating a goroutine costs two system calls (`mmap`, `mprotect` for the
guard page) and a page fault. `daisy` (a chain of goroutines) takes
0.204–0.208 s on 8 workers against Go's 0.10 s.

## Known so far (M25 T5)
- Mapping stacks in 8 MiB chunks (one `mmap` per chunk, one `mprotect` per guard) brought daisy to 0.19 s, but made mutexcount 0.24–0.43 s instead of 0.09–0.19 s. Two explanations were tried and both failed (structure layout, stack colouring), so the change was reverted.

## Open questions (resolve before activating)
- Profile the mutexcount regression first. `perf` needs `kernel.perf_event_paranoid <= 2` on this machine.
- Cache freed stacks per worker instead of chunked mapping? Lazy guard pages?
- Bar: daisy vs Go, with no regression on the M25 table.

Tasks are written when this plan is activated, not before.
