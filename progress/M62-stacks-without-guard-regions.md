# Progress: M62-stacks-without-guard-regions

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0086 accepted; decision 2 the human's; 5 tasks written). No task started. Ready task: T1 (no dependency on M66); T2 follows T1. T3 and T5 also need M66-goroutine-stack-reuse done (stack reuse tiers, retained mappings).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0086 decision 2: S4 with S2's strict switch: guard pages while the mapping budget lasts (always on 6.13+); beyond it checked stacks whose every C-library call switches to a guarded per-worker stack. S3 (fixed headroom for C calls, no switch) rejected; S2-leaf (an allow-list) only later, separately decided, if the switch cost proves to matter.
- 2026-12-09 (planning, delegated): 0086 decision 1: a clearer failure at the cap first (read vm.max_map_count, tell it from out-of-memory, name the sysctl).
- 2026-12-09 (planning, delegated): 0086 decision 3 (a): GBC emits the prologue check in C, frame bound verified with -fstack-usage; -fsplit-stack rejected.
- 2026-12-09 (planning, delegated): 0086 decision 4: checks always compiled in if T2 measures at most 3% on call-heavy benchmarks and 5% on the M25 table, else behind gbc build -stackcheck.
- 2026-12-09 (planning, delegated): 0086 decision 5: target 200 000 live goroutines on 6.8 with the default limit, the M25 table within 5%.
- 2026-12-09 (planning, delegated): 0086 decision 6: beside M33's paths; GBC_STACKGUARD=check forces checked stacks, auto switches to them at the budget (80% of vm.max_map_count minus the mappings at start-up); a stack never changes kind across M66's tiers.
- 2026-12-09 (planning, delegated): activated while M66 is active; T3 and T5 state their dependency on M66 in their text.

## Blockers
- (none)

## Log
- 2026-12-09: approved (the human: "activate all four", under the delegation); design 0086 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
