---
id: M31-goroutine-stacks
title: Goroutine stack allocation
status: done
approved: 2026-11-16
shipped: 2026-11-17
priority: 31
summary: Cheaper goroutine stack setup (daisy is 2x Go) without slowing other programs
---

# M31: Goroutine stack allocation

## Retrospective
- **Shipped:** diagnosis (T1): M25's chunked-stack mutexcount regression did not reproduce (best of 3 on a benchmark spreading 125–260 ms); the real remaining cost is the guard `mprotect` per stack; a real mutexcount regression from 1bd055f found on the way and fixed (7507489). Goroutine stacks carved from worker-local 8 MiB chunks, one `mmap` per chunk, mapping count unchanged (T2); docs and the M25 table refreshed against Go (T3). Per-worker reuse of freed stacks already existed (M25).
- **Results (8 workers, `-release`, `perf stat -r 30` ×3 interleaved, a3c3661):** daisy 0.214–0.218 → 0.197–0.202 s, best of 3 0.18–0.19 s (bar ≤ 0.21, revised from 0.15; Go 0.10 s); every other M25-table benchmark within noise or faster (pingpong −20%, attributed to the worker structure's layout). Stress 500 runs (5 seeds × 1, 2, 3, 4, 8 workers × 20), `make sanitize`, `make tsan`, `make check` green; fuzz clean.
- **Surprises:** the milestone's premise (a chunking regression) was measurement noise; `make tsan` over the scheduler tests needs more than `go test`'s default 10-minute timeout (TestSchedExitPark ~12 min under TSan).
- **Follow-ups:** M33 (guard regions with `MADV_GUARD_INSTALL`, Linux ≥ 6.13) for the remaining ~0.1 s; a maintenance fix giving the Makefile's tsan target a longer `-timeout`.
- **Lessons promoted:** `TestSchedCounterAlone` → `TestSchedGlobalsLayout` (maintenance); proposed for AGENTS.md (open, for the human): measure noisy benchmarks with `perf stat -r 30` rather than best of 3.
- Commits: `7306450` (T1), `a3c3661` (T2), `81a6798` (T3); maintenance `7507489`, `41fe8c7`.

Split out of M25 (T5's performance bar) in the 2026-11-16 close-out.

## Goal
Creating a goroutine costs two system calls (`mmap`, `mprotect` for the
guard page) and a page fault. `daisy` (a chain of 20 000 goroutines)
takes 0.204–0.208 s on 8 workers against Go's 0.10 s.

## Known so far (M25 T5)
Mapping stacks in 8 MiB chunks (one `mmap` per chunk, one `mprotect` per
guard) brought daisy to 0.19 s, but made mutexcount 0.24–0.43 s instead of
0.09–0.19 s. Two explanations were tried and both failed (structure layout,
stack colouring), so the change was reverted.

## Design
No language change; recorded in 0017 when implemented. Decisions taken in
the 2026-11-16 planning session: profile the regression with `perf` first
(the human enables it: `kernel.perf_event_paranoid` ≤ 2), then choose
between chunked mapping and per-worker reuse of freed stacks, or combine
them.

## Constraints
- Stack overflow still hits a guard page (a fixture checks it); ASan/TSan fiber annotations stay correct.
- Concurrency constraints of M25 (both runtimes, sanitizers, `GBC_MAXPROCS` 1–8, repeated).
- `vm.max_map_count` behavior no worse than today (live-goroutine limit documented).

## Out of scope
Growable or segmented stacks (need prologue checks); more than ~32 000 live goroutines.

## Acceptance (milestone)
- 8 workers, best of 3, `-release`: `daisy` ≤ 0.21 s (revised from 0.15 s, see Plan changes); no M25-table benchmark more than 5% slower. Results with date and commit.
- `make check`, `make sanitize`, `make tsan` green; `TestSchedStress` green on 1, 2 and 8 workers.
- 0017 (stack allocation, unresolved questions), docs/limitations.md and docs/performance.md updated.

## Tasks
In `M31-goroutine-stacks.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-11-17 | Design: chunked stack mapping (one `mmap` per 8 MiB, an `mprotect` per guard) plus per-worker reuse of freed stacks. `daisy` bar ≤ 0.15 s → ≤ 0.21 s: on Linux 6.8 each guard page costs an `mprotect` (~0.1 s for 20 000 stacks; without guards daisy runs 0.106 s), and cheap guard regions (`MADV_GUARD_INSTALL`) need Linux 6.13 (queued as M33). | human (planning session) |
