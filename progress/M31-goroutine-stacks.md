# Progress: M31-goroutine-stacks

## Current State  (rewritten each session)
- **Closed 2026-11-17** (planning session, close-out): all tasks done, milestone acceptance met (with the recorded plan changes); retrospective in the plan; plan moved to `plans/done/`.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): profile the chunked-stack regression with perf first (human enables kernel.perf_event_paranoid <= 2), then chunked mapping and/or per-worker reuse; bar daisy <= 0.15 s, others within 5%.
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): the M25 chunked-stack regression is not reproducible; the real limit is the guard mprotect per stack (see Plan change requests).
- 2026-11-16 (T1): measure noisy benchmarks with `perf stat -r 30` (mean and error) rather than best of 3: best of 3 called a real 10-20% mutexcount regression noise in M30 and likely reported a phantom one in M25.
- 2026-11-17 (planning, human): option (a) of the T2 request: chunked mapping plus per-worker reuse of freed stacks, daisy bar <= 0.21 s; MADV_GUARD_INSTALL queued as M33.

- 2026-11-17 (T2): chunk = 8 MiB rounded down to whole stacks (no tail waste); stacks needing more than a quarter chunk get their own mapping; stacks are never returned to a chunk, only munmapped (partial unmap) when the global cache overflows.
- 2026-11-17 (close-out): closed per the human's 2026-11-17 instruction to proceed through the close-outs.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open). Note for a maintenance fix: `make tsan` over the TestSched* tests exceeds go test's default 10-minute timeout (TestSchedExitPark ~12 min under TSan); the Makefile's tsan target could pass `-timeout 90m`.

## Plan change requests
- (decided 2026-11-17: option a) 2026-11-16, T2: the bar `daisy` <= 0.15 s (8 workers) cannot be met with a guard page per stack on this machine (Linux 6.8). Measured (perf stat -r 10): current 0.223 s, chunked mapping 0.203 s, chunked without guards 0.106 s (Go 0.103 s). Every stack needs one `mprotect` (a VMA split, 4-7 us, ~0.1 s for 20 000 stacks); reuse of freed stacks does not help daisy (all 20 000 goroutines are alive at once); `MADV_GUARD_INSTALL` (guard regions without VMA splits) needs Linux 6.13. Options: (a) ship chunked mapping (one mmap per 8 MiB) plus per-worker reuse of freed stacks: daisy ~0.20 s, spawn and other creators save the mmap; set the bar to <= 0.21 s; (b) (a) plus `MADV_GUARD_INSTALL` when the kernel has it (falls back to mprotect), bar met only on >= 6.13, not verifiable here; (c) drop per-stack guard pages for a software check (stack-pointer comparison in function prologues): meets the bar but is a design change with a per-call cost, outside M31's scope; (d) close M31 as is. Recommendation: (a), with (b) as a follow-up when a newer kernel is available for testing.
## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed: `f := Show[int]` rejected ("generic function values are not supported"); a generic insertion sort rejected at `s[j], s[j-1] = s[j-1], s[j]` (moves out of a view for a type parameter); perf blocked (`kernel.perf_event_paranoid` = 4).
- Wrote the plan and tasks (and design 0029/0030 for M28/M29); approved by the human.

### Session: 2026-11-16, implementation (T1)
- Variants built from `gbc emit-c` output with gbc_stack_alloc replaced: chunked (one 8 MiB mmap per chunk, mprotect per guard) and chunked without guards; also on the M25 runtime (7d8b6a2).
- Commands: `GBC_MAXPROCS=8 perf stat -r 5|10|30 -e task-clock,cycles,instructions,cache-misses,page-faults,context-switches,cpu-migrations ./<bench>_<variant>`; `GBC_MAXPROCS=8 perf record -g ./daisy_cur` + `perf report --no-children`; `GBC_MAXPROCS=1 strace -f -c ./daisy_<variant>`; `/usr/bin/time -f "%U %S %R"`.
- mutexcount current vs chunked: 0.148+-0.004 vs 0.159+-0.011 s (perf stat -r 5), same IPC/cache misses; on the M25 runtime 0.213/0.191 vs 0.205/0.191 s (-r 30, two rounds). No regression.
- Found and fixed a real mutexcount regression from 78ca491 (0a31e8b, maintenance).
- daisy: see the evidence; the guard mprotect costs ~0.1 s. T2 stopped on a plan change request.

### Session: 2026-11-17, planning
- Decided the T2 request (plan Plan changes row, acceptance texts); queued M33 (guard regions).

### Session: 2026-11-17, implementation (T2)
- gbc_stack_carve (worker-local chunks). Measured old/new interleaved (perf stat -r 30 x3): daisy -8%, others within noise or faster. Stress 500 runs, sanitize, tsan (with -timeout 90m), make check green.

### Session: 2026-11-17, implementation (T3)
- limitations.md and performance.md (M25 table refreshed with Go). make fuzz FUZZTIME=120s clean (1.49M execs).

### Session: 2026-11-17, planning (close-out)
- Retrospective written into the plan; status done, shipped 2026-11-17; plan and tasks moved to plans/done/.
