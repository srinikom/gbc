# Progress: M62-stacks-without-guard-regions

## Current State  (rewritten each session)
T1 done 2026-12-10 (lane d): the mapping-limit message. Next: T2
(prototype prologue check, cost and frame bound). T3 and T5 need M66
done: its three tasks are done (2026-12-10) but its close-out (planning
session, with a pending plan change request on T2's bars) has not
happened.

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0086 decision 2: S4 with S2's strict switch: guard pages while the mapping budget lasts (always on 6.13+); beyond it checked stacks whose every C-library call switches to a guarded per-worker stack. S3 (fixed headroom for C calls, no switch) rejected; S2-leaf (an allow-list) only later, separately decided, if the switch cost proves to matter.
- 2026-12-09 (planning, delegated): 0086 decision 1: a clearer failure at the cap first (read vm.max_map_count, tell it from out-of-memory, name the sysctl).
- 2026-12-09 (planning, delegated): 0086 decision 3 (a): GBC emits the prologue check in C, frame bound verified with -fstack-usage; -fsplit-stack rejected.
- 2026-12-09 (planning, delegated): 0086 decision 4: checks always compiled in if T2 measures at most 3% on call-heavy benchmarks and 5% on the M25 table, else behind gbc build -stackcheck.
- 2026-12-09 (planning, delegated): 0086 decision 5: target 200 000 live goroutines on 6.8 with the default limit, the M25 table within 5%.
- 2026-12-09 (planning, delegated): 0086 decision 6: beside M33's paths; GBC_STACKGUARD=check forces checked stacks, auto switches to them at the budget (80% of vm.max_map_count minus the mappings at start-up); a stack never changes kind across M66's tiers.
- 2026-12-09 (planning, delegated): activated while M66 is active; T3 and T5 state their dependency on M66 in their text.
- 2026-12-10 (T1): the mapping count is compared with vm.max_map_count - 64 when a stack mmap or mprotect fails with ENOMEM on the mprotect path (counting /proc/self/maps lines only then); the guard-region path keeps the out-of-memory message. The old combined message is gone.

## Blockers
- (none)

## Log
- 2026-12-09: approved (the human: "activate all four", under the delegation); design 0086 accepted, tasks written.
- 2026-12-10 (lane d, T1): gbc_stack_fail, vm.max_map_count read at start-up on the mprotect path, TestSchedMapCountCap; docs.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
