# Progress: M26-compile-time

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 (9ea8f9e) and T2 (88c71f7) done; branch `m26-t2-units` superseded by 88c71f7 (kept, not merged).
- **Next action:** T3 (parallel compilation of units, GBC_JOBS).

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

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- 2026-11-16 (T2, decided in planning: build modes, a variant of (a)+(c)): **separate compilation costs run time and size.** Measured on 10a7d41 vs 9c2edcd, best of 5: deferloop +15-18%, textproc +11%, mutexcount ~+20% (noisy benchmark); the other 19 benchmarks within 5%; binaries +10-21% (+2% for parsum/fanin). Causes found: (1) runtime globals and functions are no longer `static`, so gcc cannot constant-fold them (deferloop: it proved the panic flag was never set and removed every panic check) or specialize the formatting code per call site (the fixed ~5 KB: gbc_fmt_int and friends now exist once in full generality); (2) no inlining across packages. Options: (a) accept the regressions and change acceptance 3 to "within 20% run time, +6 KB size" (compile time is the milestone's goal); (b) allow `-flto` for the final link only when `-O2` and the build is cached (out of scope today; costs link time, likely most of the gain for warm builds); (c) keep one-file builds as the default and use units only for `-O0`/tests (simplest; gives the test-suite speedup, not the user-build one). Note for T4: textproc's main unit alone takes 0.36 s at -O2 (0.04 s parsing), so the warm-build bar (<= 0.35 s) is not reachable with units as they are; a decision on (a)-(c) should revisit that bar too.

## Blockers
- (resolved by the 2026-11-16 plan change: bounds revised, `-release` added as T5) T2 acceptance 3 (run time within 5%, size within 10%). Tried: (1) inline fast paths for the runtime functions gcc had inlined into generated code (mutex lock/unlock, defer list push, defer end, string/buffer/error helpers, std one-liners): deferloop +38% -> +17%, mutexcount 2x -> ~1.2x; (2) generated functions used only in their own unit stay `static`: closures +19% -> 0%, maps +12% -> 0%; (3) small functions called from another package's unit emitted `static inline` in the shared header: no change for textproc, reverted. Stopped after the third attempt (AGENTS.md).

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

