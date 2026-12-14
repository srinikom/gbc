---
id: M62-stacks-without-guard-regions
title: Many goroutines on Linux 6.12 and older
status: active
priority: 81
approved: 2026-12-09
approval: delegated by the human (2026-12-09; the human: "activate all four"); soundness decision of design 0086 by the human (2026-12-09): 2 (S4 with S2's strict switch)
summary: Lift the ~32 000 live-goroutine limit on kernels without MADV_GUARD_INSTALL (Linux <= 6.12), accepting slower spawns or calls, without giving up stack-overflow detection
---

# M62: Many goroutines on Linux 6.12 and older

Queued 2026-12-05 at the human's request ("lets queue plan for cases
where we have 6.12 or lower. Even it means lower perf."). Design drafted
2026-12-09 ([0086](../../docs/design/0086-stacks-without-guard-regions.md),
accepted the same day: decision 2 the human's, the rest under the
delegation). Approved 2026-12-09 under the human's delegation (the
human: "activate all four"), on main e592696b, while M66 is active:
unguarded stacks are recycled through M66's tiers, and M66 keeps
retained mprotect stacks' mappings at the peak, which the mapping
budget must count, so T3 and T5 wait for M66 to be done (stated in
their text). T1 (clearer failure) and T2 (measurement) do not depend
on M66.

## Goal
Before Linux 6.13, every goroutine stack's guard page is set with
`mprotect`, which splits the stack's mapping: two mappings per goroutine,
so the default `vm.max_map_count` (65 530) caps a program at about
32 000 live goroutines (docs/limitations.md, M33). M33 lifts the cap only
where `MADV_GUARD_INSTALL` exists (6.13+). On 6.12 and older a program
that spawns more goroutines should keep running, even if spawns or calls
get slower. Overflowing a goroutine stack must still be detected and
reported as today: the fatal error and exit status are unchanged, and no
overflow may silently write into another stack (memory safety; the
human decides anything that weakens this).

A hardware guard cannot cost fewer than two mappings per stack before
6.13 (0086 "Why a hardware guard cannot get cheaper"), so lifting the
cap means stacks without guard pages whose overflow is caught in
software; the human decided how (0086 decision 2, below).

## Decided
- **The human, 2026-12-09 (0086 decision 2, soundness): S4 with the
  strict S2 switch.** Guard pages while the mapping budget lasts (always
  on 6.13+); beyond it checked stacks whose every C-library call
  switches to a guarded per-worker stack. S3 (fixed headroom for C
  calls, no switch) rejected; S2-leaf (an allow-list of C functions left
  on the goroutine stack) only later, separately decided, if the switch
  cost proves to matter.
- Decided (delegated, 2026-12-09): decision 1, a clearer failure at the
  cap (read `vm.max_map_count`, tell it from out-of-memory, name the
  `sysctl`), first in any case.
- Decided (delegated, 2026-12-09): decision 3 (a), GBC emits the
  prologue check in C, the frame bound verified with `-fstack-usage`;
  `-fsplit-stack` rejected (calls into unsplit code get a fixed 16 KiB
  assumption and need the gold linker; libgcc's segments are extra
  mappings).
- Decided (delegated, 2026-12-09): decision 4, checks always compiled in
  if T2 measures at most 3% on call-heavy benchmarks and 5% on the M25
  table, else behind `gbc build -stackcheck`.
- Decided (delegated, 2026-12-09): decision 5, target 200 000 live
  goroutines on 6.8 with the default limit, M25 table within 5% (not
  1 000 000: 8-16 GB resident).
- Decided (delegated, 2026-12-09): decision 6, beside M33's paths:
  `GBC_STACKGUARD=check` forces checked stacks, `auto` switches to them
  at 80% of the mapping budget, headroom reserved on top of the stack
  size, a stack never changes kind across M66's reuse tiers.
- Rejected: unmapped holes as guards and `MAP_GROWSDOWN` stacks (0086
  motivation).

## Open questions (planning)
- Size: T3-T4 are large (prologue checks in codegen and the runtime;
  every C library call through a stack switch). After T3's numbers, a
  plan change may split T4-T5 into a follow-up plan.
- S2-leaf (an allow-list of C functions left on the goroutine stack):
  not in this plan; only later and separately decided by the human if
  T4's switch cost proves to matter.

## Tasks
[M62-stacks-without-guard-regions.tasks.yaml](M62-stacks-without-guard-regions.tasks.yaml).
Design: [0086](../../docs/design/0086-stacks-without-guard-regions.md).

| ID | Task | Deps |
|----|------|------|
| T1 | Clearer fatal error at the `vm.max_map_count` cap (reads the limit; tells it from out-of-memory) | — |
| T2 | Prototype prologue check: cost on call-heavy benchmarks and the M25 table, frame bound `H`; decision 4's gate | T1 |
| T3 | Checked stacks: prologue checks in generated and runtime C, `-fstack-usage` verification, `GBC_STACKGUARD=check`, overflow fixtures | T2 (and M66) |
| T4 | C library calls from checked stacks on a guarded per-worker C stack (S2's strict switch), callback audit, switch cost | T3 |
| T5 | Hybrid `auto` (guarded until the mapping budget, then checked), 200 000 goroutines on 6.8, docs | T4 (and M66) |

## Depends on
- M66-goroutine-stack-reuse (active; stack reuse tiers and retained
  mappings) for T3 and T5, stated in their text (deps name only this
  plan's tasks); T1 and T2 do not.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|

## Constraints
- Runtime and codegen only: libc and pthreads, no new dependencies
  (`TestNoGCDependencies`).
- Overflow detection never weaker than today; `sched_overflow` fixtures
  run on every path; `make sanitize` and `make tsan` green.

## Out of scope
Other operating systems and architectures; growable stacks (`-fsplit-stack`
rejected, 0086 decision 3).
