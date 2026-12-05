---
id: M62-stacks-without-guard-regions
title: Many goroutines on Linux 6.12 and older
status: queued
priority: 54
summary: Lift the ~32 000 live-goroutine limit on kernels without MADV_GUARD_INSTALL (Linux <= 6.12), accepting slower spawns or calls, without giving up stack-overflow detection
---

# M62: Many goroutines on Linux 6.12 and older

Queued 2026-12-05 at the human's request ("lets queue plan for cases
where we have 6.12 or lower. Even it means lower perf."). Not planned or
approved yet: the open questions below are for a planning session.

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

## Candidate approaches (to compare in planning)
1. **Software stack checks.** The compiler emits a prologue check
   (stack pointer against the goroutine's limit) in every generated
   function, as Go does, so stacks need no guard page and can be carved
   from a few large mappings. Cost: a compare and branch per call. Open:
   libc and runtime C code is not checked, so each stack needs headroom
   for the deepest libc call, and how to make that bound sound.
2. **gcc's `-fsplit-stack`.** Segmented stacks from libgcc: no guard
   pages, and stacks grow on demand (smaller stacks per goroutine). Open:
   clang support, cost of calls into unsplit libc code (`__morestack`
   switching to a large stack), interaction with ASan/TSan and with the
   scheduler's context switch.
3. **Hybrid.** Keep `mprotect` guards for the first N goroutines (fast
   path, unchanged), then switch to stacks checked by approach 1 when the
   mapping count nears `vm.max_map_count`. Needs approach 1's checks
   compiled in anyway.
4. **Better failure only.** Read `vm.max_map_count` at start-up and fail
   a spawn that would exceed it with a clear fatal error naming the
   limit and the `sysctl` to raise it. Cheap, but does not lift the cap;
   likely worth doing regardless.

## Open questions
- Which approach (or combination)? Is a per-call cost acceptable for
  every program, or only behind a flag or when the probe reports no
  guard regions (two code paths emitted, chosen at start-up)?
- How is overflow detected soundly in C code the compiler does not
  generate (libc, runtime, extern C)? Fixed headroom with a guard
  elsewhere, or keep a guard page only where C code runs?
- Target: how many live goroutines (100 000? 1 000 000?) and what
  slowdown is acceptable on the M25 table?
- Does it replace M33's `mprotect` fallback, or sit beside it with
  `GBC_STACKGUARD` gaining a value?

## Constraints
- Runtime and codegen only: libc and pthreads, no new dependencies
  (`TestNoGCDependencies`).
- Overflow detection never weaker than today; `sched_overflow` fixtures
  run on every path; `make sanitize` and `make tsan` green.

## Out of scope
Other operating systems and architectures; growable stacks unless
approach 2 is chosen.
