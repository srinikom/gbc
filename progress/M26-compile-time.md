# Progress: M26-compile-time

## Current State  (rewritten each session)
- **Closed 2026-11-17** (planning session, close-out): all tasks done, milestone acceptance met (with the recorded plan changes); retrospective in the plan; plan moved to `plans/done/`.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): cache runtime/stdlib objects and compile units in parallel; shrinking emitted C is not in M26.
- 2026-11-16 (planning, human): the borrow checker's loan-dataflow rework is dropped; T1 corrects the stale numbers instead.

- 2026-11-16 (T1): the generated large-function programs are committed as bench/bigfunc_gen.py (the planning session's generator was a scratch file); its programs are simpler than the planning ones (585 KB of C, gcc 0.43 s, vs 1.1 MB and 10 s), so both numbers are recorded.

- 2026-11-16 (T2, branch only): type descriptors and method tables have one definition per program (`extern const` in the shared header, defined in the main package's unit): interface type assertions compare descriptor addresses, so per-unit `static` copies would break them.
- 2026-11-16 (T2, branch only): runtime split is mechanical (runtime.Split classifies each top-level `static` declaration; anything it cannot classify fails TestSplitRuntime), so the runtime source keeps its one-file layout; hot paths are marked `static inline` in the source.
- 2026-11-16 (planning, human): build modes: units, cache and jobs by default; `-release` builds one C file for full speed and is used by bench/run.sh (0027 decision 5). Default builds may be up to 20% slower in run time and 25% larger.
- 2026-11-16 (planning, human): textproc warm-build bar 0.5 s instead of 0.35 s.
- 2026-11-16 (T2): gbc_mutex_lock/unlock stay out-of-line functions in the rt unit: inlined into a tight lock/unlock loop, the holder re-takes the lock before spinning waiters see it free, they park, and mutexcount ran 60% slower than the one-file build (where gcc kept the calls).
- 2026-11-16 (T2): codegen calls gbc_fmt_int_v for an integer formatted with the constant gbc_fmt_v (Print*/Sprint*); without it every program printing an integer linked gbc_fmt_int's %c/%q/%U paths (+5 KB), which the one-file build had specialized away.
- 2026-11-16 (T3): the conditional runtime definitions (scheduler, channels, locks) stay in one part: spread over the three parts, mutexcount's median went 0.208 -> 0.262 s; together, 0.176 s (one-file build: 0.169 s).
- 2026-11-16 (T3): gcc runs in the temporary build directory with relative file names, so objects carry no temporary path and builds are reproducible (TestBuildJobsIdentical compares binaries, not just output).
- 2026-11-17 (planning, human): T3 cold-build bar bounded at <= 0.65 s with 8 jobs (option a of the T3 request).

- 2026-11-17 (T4): the cache key covers the unit file name; stdlib units are named `std_<pkg>.c` instead of by position, so a cached object is byte-identical to a fresh compile in any program.
- 2026-11-17 (T5): the one-file program (emit-c, -release) is built from the unsplit runtime (static definitions); `/* @unit-inline */` marks runtime functions that are `static inline` only for unit builds, and OneFile drops that `inline`. gbc_mutex_lock/unlock are noinline.
- 2026-11-17 (close-out): closed per the human's 2026-11-17 instruction to proceed through the close-outs.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- 2026-11-16 (T2, decided in planning: build modes, a variant of (a)+(c)): **separate compilation costs run time and size.** Measured on 10a7d41 vs 9c2edcd, best of 5: deferloop +15-18%, textproc +11%, mutexcount ~+20% (noisy benchmark); the other 19 benchmarks within 5%; binaries +10-21% (+2% for parsum/fanin). Causes found: (1) runtime globals and functions are no longer `static`, so gcc cannot constant-fold them (deferloop: it proved the panic flag was never set and removed every panic check) or specialize the formatting code per call site (the fixed ~5 KB: gbc_fmt_int and friends now exist once in full generality); (2) no inlining across packages. Options: (a) accept the regressions and change acceptance 3 to "within 20% run time, +6 KB size" (compile time is the milestone's goal); (b) allow `-flto` for the final link only when `-O2` and the build is cached (out of scope today; costs link time, likely most of the gain for warm builds); (c) keep one-file builds as the default and use units only for `-O0`/tests (simplest; gives the test-suite speedup, not the user-build one). Note for T4: textproc's main unit alone takes 0.36 s at -O2 (0.04 s parsing), so the warm-build bar (<= 0.35 s) is not reachable with units as they are; a decision on (a)-(c) should revisit that bar too.
- (decided 2026-11-17: option a, bar <= 0.65 s) 2026-11-16, T3 acceptance 1 (cold textproc build <= 0.6 s with 8 jobs, not met; see Blockers): either (a) bound the cold textproc build at <= 0.65 s with 8 jobs on this 4-core/8-thread machine (measured best 0.60, median 0.64; 1.05 s before M26), or (b) keep 0.6 s and add a task for what would meet it (cross-unit work on the program's own unit: splitting `main`'s package unit below the 256 KB threshold, which trades run time, or a faster codegen for large functions). Recommendation: (a); the warm-build bar of T4 (<= 0.5 s) is the one users feel on every edit.
- (decided 2026-11-17: option a, bar <= 0.12 s) 2026-11-17 (T4 acceptance 2, warm fib build <= 0.08 s, not met; see Blockers): measured best 0.114 s, median 0.117 s (T1 whole build 0.16-0.17 s); textproc's warm bar is met (0.467 s). Options: (a) bound the warm fib build at <= 0.12 s, recording that a small program's warm build is the user unit (~0.075 s: shared header ~0.03 s + its code) plus the link (0.03 s); (b) keep 0.08 s and add a task: precompile the runtime part of the shared header (a cached `.gch`, -0.015 s measured), use lld or gold when installed (-0.01 s), and shrink the declarations the header carries (it is 74 KB for a 1 KB program). Recommendation: (a), with (b) queued as a separate idea if small-program build latency matters.
- (decided 2026-11-17: option a) 2026-11-17 (T5 acceptance 1, run time within 5% and size within 10% of T1): met for 20 of 22 benchmarks. mutexcount +6% by median (within its run-to-run spread; the same lock code built by hand measured -1%); generics file +21.3% while its code grows 4.1% (.text crosses a 4 KB page boundary). Options: (a) accept both, measuring size as `size` text+data rather than file bytes and noisy benchmarks by median of interleaved rounds; (b) keep the bars and chase layout effects. Recommendation: (a).

## Blockers
- (resolved by the 2026-11-16 plan change: bounds revised, `-release` added as T5) T2 acceptance 3 (run time within 5%, size within 10%). Tried: (1) inline fast paths for the runtime functions gcc had inlined into generated code (mutex lock/unlock, defer list push, defer end, string/buffer/error helpers, std one-liners): deferloop +38% -> +17%, mutexcount 2x -> ~1.2x; (2) generated functions used only in their own unit stay `static`: closures +19% -> 0%, maps +12% -> 0%; (3) small functions called from another package's unit emitted `static inline` in the shared header: no change for textproc, reverted. Stopped after the third attempt (AGENTS.md).
- 2026-11-16 (T3): cold textproc build <= 0.6 s with 8 jobs not met (best 0.600–0.614 s, median 0.633–0.650 s; 0.585 s once). Tried: (1) the runtime unit (0.53 s, the critical path) split into three parts: fib's cold build 0.48 -> 0.25 s, but balancing by bytes left the first part with all the unconditional code (the others were mostly thread code a sequential program does not compile), so only the unconditional definitions are balanced and the conditional ones share the last part; (2) units started in reverse order (the program's package first: it started at 0.23 s behind 8 others): 0.67 -> ~0.6 s; (3) `-pipe`: no change; (4) the other units at `nice 15`, and GBC_JOBS 4 or 6: no gain (jobs=6: best 0.589, median 0.616). What remains is the program's own unit: 0.39 s alone (codegen of `F_main`: 0.31 s; the shared header parses in 0.05 s), 0.51 s while sharing the 4 hyperthreaded cores; with the front end (0.06 s) and link (0.03 s) the floor on this machine is ~0.48 s only if that unit had a core to itself.
- (resolved by the 2026-11-17 plan change: bar <= 0.12 s) 2026-11-17 (T4): warm fib build <= 0.08 s not met (best 0.114 s). Breakdown: the program unit at -O2 0.07-0.08 s (header alone 0.03 s), link 0.03 s (bfd). Tried: (1) the runtime declarations as a precompiled header: unit 0.06 s; (2) `-fuse-ld=lld`: link 0.02 s. Together ~0.09 s plus the driver. Stopped (AGENTS.md: two attempts); T4 back to todo.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Measured (gcc 11, x86-64): `textproc` 0.04 s in `gbc emit-c`/`check`, 0.95 s `gbc build`; gcc alone on its 260 KB of C: 0.38 s `-O0`, 0.57 s `-O1`, 0.89 s `-O2`. `fib` builds in 0.16 s; the runtime headers are 108 KB.
- Generated 5000-line single-function programs (scratchpad, Python generator): `gbc check` 0.18 s with short-lived references, 0.50 s with 1250 references live to the end; `emit-c` 0.17 s producing 1.1 MB of C; gcc `-O2` 10.1 s. docs/limitations.md's "4.5 s" is stale.
- Wrote 0027, the plan and five tasks; approved.

### Session 2: 2026-11-16, implementation (T1)
- Baseline: `go test ./internal/driver -count=1` 143.5 s / 143.9 s wall, 254 s user, 20 s sys (9e336c8, 8 CPUs).
- Compile-time table in docs/performance.md; limitations and gbc_vs_rust corrected.

### Session 3: 2026-11-16, implementation (T2, not finished)
- Implemented units on branch `m26-t2-units` (10a7d41): all `go test ./...` pass, `make check` green there.
- Size/time bounds not met after three attempts (Blockers); plan change request filed. Master unchanged apart from progress and evidence.
- Split build of textproc, per unit at -O2: rt 0.50 s, std 0.18, prelude 0.07, unicode/utf8 0.11, strconv 0.16, unicode 0.09, strings 0.17, main 0.36 (serial total ~1.6 s vs 0.96 s one file; T3/T4 would compile them in parallel and cache all but main).

### Session: 2026-11-16, planning (T2 plan change)
- Decided build modes (units default, `-release` single file), revised T2's run-time/size bounds and T4's warm bar, added T5 (`-release`) and renumbered docs to T6; 0027 decision 5 written.

### Session: 2026-11-16, implementation (T2)
- Cherry-picked the branch onto main; found and fixed the mutexcount regression (inlined lock) and the fixed size cost (fmt_int); all fixtures, sanitizers and benchmark bounds met.

### Session: 2026-11-16, implementation (T3)
- Parallel unit compilation (GBC_JOBS / BuildOptions.Jobs, default NumCPU), the runtime unit in three parts, splitting of package units above 256 KB, deterministic compile errors; three new driver tests. make check, sanitize and tsan green.
- Two maintenance fixes found on the way (progress/maintenance.md): NumGoroutine after Wait (2c341af) and run/sched_sleep's spacing (e76ecb1).
- Blocked on the cold-build bar (Blockers); plan change request filed.

### Session: 2026-11-17, planning
- Decided the T3 plan change request: bar <= 0.65 s (plan Plan changes row; T3 acceptance text revised).

### Session: 2026-11-17, implementation (T3)
- Re-measured the cold textproc build against the revised bar on 51a2c79 (15 builds, GBC_JOBS=8): best 0.605 s, median 0.636 s. T3 done.

### Session: 2026-11-17, implementation (T4)
- Object cache for the rt and stdlib units (`internal/driver/cache.go`), `-x`, `gbc clean -cache`, `GBC_CACHE`, hermetic `TestMain`; stdlib units named after their package so cached objects match fresh ones. Warm textproc 0.467 s (met); warm fib 0.114 s (not met; plan change request); driver tests 262.5 -> 211 s. T4 back to todo pending the decision; the human accepted the times (bar <= 0.12 s), T4 done.

### Session: 2026-11-17, implementation (T5)
- `-release`: one C file, one compiler command. First measurement showed the one-file C had kept T2's non-static runtime (binaries +45-110%, deferloop +15%, mutexcount +46%); fixed by building it from the unsplit runtime with every generated function static, dropping `inline` on the 10 unit-only fast paths, and noinline mutex lock/unlock. Now within bounds except mutexcount (+6%, noise-level) and generics' file size (+21%, page rounding): decision requested; the human accepted both, T5 done.

### Session: 2026-11-17, implementation (T6)
- Compile-time table (cold/warm, 1 and 8 jobs, -release) in docs/performance.md; 0027 implemented with Tests; 0002, limitations, testing updated; make fuzz FUZZTIME=120s clean (1.79M executions). All M26 tasks done.

### Session: 2026-11-17, planning (close-out)
- Retrospective written into the plan; status done, shipped 2026-11-17; plan and tasks moved to plans/done/.
