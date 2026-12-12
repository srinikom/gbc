# Progress: M62-stacks-without-guard-regions

## Current State  (rewritten each session)
T1 and T2 done 2026-12-10 (lane d). T2: prototype check behind the
hidden GBC_STACKCHECK_PROTO=1; decision 4's gate failed (sorting +14%,
pingpong +8%), so checks go behind `gbc build -stackcheck`; H = 64 KiB.
Next: T3 (checked stacks), whose acceptance needs M66 done with its
close-out evidence: M66's tasks are all done but its close-out (a
planning session; T2's plan change request on the exit bars) has not
happened, so T3 waits. Prototype measurement setup: build each bench
with and without GBC_STACKCHECK_PROTO=1, interleave with tm.go.

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0086 decision 2: S4 with S2's strict switch: guard pages while the mapping budget lasts (always on 6.13+); beyond it checked stacks whose every C-library call switches to a guarded per-worker stack. S3 (fixed headroom for C calls, no switch) rejected; S2-leaf (an allow-list) only later, separately decided, if the switch cost proves to matter.
- 2026-12-09 (planning, delegated): 0086 decision 1: a clearer failure at the cap first (read vm.max_map_count, tell it from out-of-memory, name the sysctl).
- 2026-12-09 (planning, delegated): 0086 decision 3 (a): GBC emits the prologue check in C, frame bound verified with -fstack-usage; -fsplit-stack rejected.
- 2026-12-09 (planning, delegated): 0086 decision 4: checks always compiled in if T2 measures at most 3% on call-heavy benchmarks and 5% on the M25 table, else behind gbc build -stackcheck.
- 2026-12-09 (planning, delegated): 0086 decision 5: target 200 000 live goroutines on 6.8 with the default limit, the M25 table within 5%.
- 2026-12-09 (planning, delegated): 0086 decision 6: beside M33's paths; GBC_STACKGUARD=check forces checked stacks, auto switches to them at the budget (80% of vm.max_map_count minus the mappings at start-up); a stack never changes kind across M66's tiers.
- 2026-12-09 (planning, delegated): activated while M66 is active; T3 and T5 state their dependency on M66 in their text.
- 2026-12-10 (T1): the mapping count is compared with vm.max_map_count - 64 when a stack mmap or mprotect fails with ENOMEM on the mprotect path (counting /proc/self/maps lines only then); the guard-region path keeps the out-of-memory message. The old combined message is gone.
- 2026-12-10 (T2): decision 4's gate failed: median change with checks fib +4.6% (−5.8/+4.6/+14.8), sorting +14.0% (+18.6/+2.3/+14.0), closures +2.7%, binarytrees −3.5%, mergesort −0.7%; M25: pingpong +8.2% (+19.6/+8.2/+1.8), fanin +6.0% (−0.6/+6.2/+6.0), others within ±4% or noise (mutexcount +48.6/−15.0/−18.0). Host, 2 workers (CPU budget), load 17-50. Outcome: checks only with gbc build -stackcheck. Default taken under the human's delegation of 2026-12-10; accepted by the human 2026-12-11.
- 2026-12-10 (T2): H = 64 KiB (¼ of the stack size, at least 64 KiB): largest runtime frame 4 192 B; generated frames above 64 KiB only in std_compress's main goroutine (102 KiB main, 393 KiB flatecore.newDeflateFast). Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-10 (T2): finding outside the plan: flatecore.newDeflateFast has a 393 KiB static frame, more than a default goroutine stack; compress/flate in a goroutine overflows with the default -stack (needs a stdlib fix or a larger -stack; not filed as a plan yet).

## Blockers
- (none)

## Log
- 2026-12-09: approved (the human: "activate all four", under the delegation); design 0086 accepted, tasks written.
- 2026-12-10 (lane d, T1): gbc_stack_fail, vm.max_map_count read at start-up on the mprotect path, TestSchedMapCountCap; docs.
- 2026-12-10 (lane d, T2): prototype (codegen.StackCheckProto, GBC_SCHK, thread-local limit), TestStackCheckProto, cost measurement (13 benchmarks x 3 variants x 3 rounds), -fstack-usage over 276 programs; 0086 'Measurements (M62 T2)'.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
