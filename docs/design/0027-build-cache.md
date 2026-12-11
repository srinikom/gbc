# 0027 — Build cache and parallel C compilation

Status: implemented (M26, 2026-11-17). Builds on 0002 (architecture), 0013 (packages),
0014 (stdlib).

## Motivation

Build time is the C compiler's (measured 2026-11-16, x86-64, gcc 11):

| program | gbc (parse → C) | gcc `-O2` |
|---|---|---|
| `bench/textproc.go` (260 KB of C) | 0.04 s | 0.89 s |
| `bench/fib.go` | — | 0.16 s whole build |
| generated 5000-line `main` (1.1 MB of C) | 0.18–0.50 s | 10 s |

Every program is one C file that textually includes the 108 KB runtime
(`gbc_rt.h`, `gbc_std.h`, `gbc_uprint.h`) and the C of every imported
standard-library package, so each build recompiles all of it, and the test
suite (a few hundred builds) spends most of its time there.

## Decisions

1. **Translation units.** A program compiles to several C files:
   * `rt`: the runtime's out-of-line code (formatting, maps' slow paths,
     scheduler, channels, panics, unicode printing tables); the hot paths
     generated code calls stay `static inline` in a runtime header;
   * one unit per standard-library package, holding the package's own
     functions, methods and types;
   * one unit per user package; a package whose C exceeds a size threshold
     (initially 256 KB) is split into several units by function.
   Types, vtables and per-type helpers (drop, clone, equality, generic
   instances) a unit needs are emitted into it as `static` definitions
   from a shared per-program header, so units never depend on each
   other's helpers. Cross-unit calls use the existing package-prefixed C
   names. Small hot stdlib functions may be marked for emission as
   `static inline` in every unit that calls them (decided by benchmark).
2. **Parallel compilation.** Units compile concurrently, up to the number
   of CPUs (`GBC_JOBS` overrides), then link with
   `-ffunction-sections -Wl,--gc-sections` so unused stdlib functions do
   not grow binaries.
   Implemented in M26 T3: the `rt` unit compiles as three parts
   (`runtime.SplitParts`): the unconditional definitions are spread over
   them by size, and the conditional ones (scheduler, channels, locks)
   stay together in the last part so calls among them remain inlinable
   (spread over the parts, mutexcount ran 25% slower). Units start in
   reverse order, the program's own packages first, as they are the
   longest compilations. gcc runs in the build directory with relative
   file names, so `GBC_JOBS=1` and `GBC_JOBS=8` builds are byte-identical;
   a compiler error is reported once, for the first failing unit in unit
   order, with its file name (`NN_name.c`). A package unit above
   `codegen.UnitSplitBytes` (256 KB of C) is split by function into
   parts named `path#2`, `path#3`, ….
3. **Cache.** The object of the `rt` unit and of every stdlib unit is
   cached, keyed by a SHA-256 of: the unit's C source, the C compiler's
   path and `--version` output, and every flag that changes code (`-O`,
   `-sanitize`, `-tsan`, scheduler and thread mode, panic strategy,
   leak check). User units are not cached (they change on every edit).
   * Location: `$GBC_CACHE`, default `os.UserCacheDir()/gbc`.
     `GBC_CACHE=off` disables it.
   * Writes are atomic (temporary file + rename), so concurrent builds
     share the cache safely; a corrupt or unreadable entry is a miss.
   * `gbc clean -cache` empties it. Entries are not expired automatically
     (the set is small: one object per stdlib package per flag set).
   * `gbc build -x` prints the C compiler commands and cache hits/misses.
   Implemented in M26 T4 (`internal/driver/cache.go`): the key also
   covers the unit's file name, which the object records; a
   standard-library unit is named after its package (`std_strings.c`)
   rather than its position, which varies between programs, so cached
   and fresh objects are identical and so are the binaries. An entry is
   the object followed by its SHA-256; a mismatch is a miss. The
   compiler's identity is its resolved path and `--version` output, taken
   once per process. A standard-library unit includes the program's
   shared header (types, prototypes, helpers), so it hits when that
   header is unchanged: rebuilding after edits inside function bodies,
   not after adding a type the header must declare.
   Embedded files (`//go:embed`, 0036 decision 3, M40) are part of the
   key through the C source: the frontend turns their contents into the
   variable's initializer, so they live in the embedding package's unit
   (the unit's key covers its source), and changing an embedded file
   always rebuilds it (`TestEmbedCacheInvalidation`).
   Since M51 T10 (0041 decision 5) every unit is cached, user packages
   too, and a key covers the unit's source and the files of the C tree it
   includes, transitively, instead of every header; unit and object
   names are tree paths (`std/strings/strings.c`).
4. **Tests use a test-only cache** (amended 2026-12-11, the human: "let's
   go with 1"; originally "Tests are hermetic: a fresh cache directory per
   `go test` run, never the user's cache"): the driver tests use a
   persistent test-only cache directory shared by every `go test` run,
   `<os.UserCacheDir()>/gbc-test` (`~/.cache/gbc-test`), overridable with
   `GBC_TEST_CACHE=<dir>`; `GBC_TEST_CACHE=fresh` restores the old fresh
   directory per run. Never the user's `gbc` cache. Why: a fresh cache
   recompiled every C unit of every fixture on every run (about 40
   compiles per fixture), and a warm cache makes the driver tests about
   3x faster. It is sound to share because the key already covers the
   unit's source and the files of the C tree it includes, transitively,
   the compiler's resolved path and `--version`, and the flags (decision
   3); lowerings and summaries are keyed by the test binary's own hash
   and their inputs' contents; entries are checksummed and written
   atomically, so concurrent `go test` processes (and worktrees) share it
   safely. Remaining risk, the same as the user cache's: system headers
   and libc are not in the key, so after upgrading them without a
   compiler version change, clear it (`rm -rf ~/.cache/gbc-test`).
   Size: a cache hit refreshes the entry's modification time (objects,
   lowerings, summaries), and the tests' `TestMain` removes files under
   the test cache unused for 7 days, at most once a day (a `trim.stamp`
   file, `TrimCache`). The user cache is not trimmed (`gbc clean -cache`).
5. **Build modes (decided 2026-11-16, M26 plan change).** Units cost run
   time: gcc can no longer inline the runtime into generated code or
   constant-fold its globals (M26 T2: deferloop +15–18%, textproc +11%,
   mutexcount ~+20%, binaries +10–21%). So:
   * the default for `gbc build`, `gbc run` and the tests is units, the
     cache and parallel jobs (fast builds, like Go's toolchain);
   * `-release` builds today's single C file (whole program in one
     translation unit, no cache, no jobs) for full run-time speed;
     `bench/run.sh` and the performance tables use it, and a subset of
     the fixtures also runs in release mode.
   Implemented in M26 T5: `BuildOptions.Release` writes `emit-c`'s file
   and compiles and links it with one compiler command and the same
   code flags as a unit build (no `-ffunction-sections`: there is
   nothing to garbage-collect across units). `TestReleaseFixtures` runs
   the gocompat, `conc_*` and `sync_*` fixtures in this mode (also under
   `make sanitize` and `make tsan`); `TestReleaseOneFile` checks the
   single command.
   Since M51 T11 (0041 decision 6) the one file is `release.c`, a unity
   build over the same C tree: the runtime as before (static), then an
   `#include` of every program unit, compiled with `-fwhole-program`;
   `gbc emit-c` still prints the one-file program.

## Ownership and safety impact

None on the language. Generated programs are the same code split
differently; cleanup, panics and the leak check are unchanged.
`TestNoGCDependencies` checks the linked result as before.

## Compatibility impact

Command-line additions only (`GBC_CACHE`, `GBC_JOBS`, `gbc clean -cache`,
`-x`, `-release`). Default builds may run up to 20% slower than before
M26 on runtime-heavy code; `-release` keeps the old speed. `gbc emit-c` keeps printing a single concatenated C file for
inspection.

## Tests

* `TestBuildJobsIdentical`: `GBC_JOBS=1` and `GBC_JOBS=8` builds of every
  run fixture are byte-identical.
* `TestUnitSplit`, `runtime.TestSplitRuntime`, `TestSplitConstructs`,
  `TestSplitParts`: the runtime and an oversized package split into units
  that compile and run.
* Compiler errors: the first failing unit in unit order is reported, with
  its file name (`TestBuildUnitError`).
* `TestCacheKey`, `TestCacheCorrupt`, `TestCacheBuilds` (also under
  `go test -race`): the key covers source, compiler and flags; corrupt
  entries are misses; concurrent builds share a cache; cold, warm and
  uncached builds are identical; a warm build hits for every runtime and
  stdlib unit.
* `TestMain` (`internal/driver`): the persistent test-only cache
  (`TestTestCacheDir`: default directory, `GBC_TEST_CACHE`, `fresh`);
  `TestTrimCache`: unused entries expire, hits refresh, one pass a day.
* `TestReleaseOneFile`, `TestReleaseFixtures` (also under `make sanitize`
  and `make tsan`), `runtime.TestOneFile`: `-release` is one compiler
  command on one file; the gocompat, `conc_*` and `sync_*` fixtures pass
  in that mode.
* Measurements: docs/performance.md "Compile time (M26, …)" and "Release
  builds (M26 T5)".

## Unresolved questions

* ~~Caching user packages~~: done in M51 T10 (0041 decision 5), keyed
  by the headers a unit includes rather than interface hashes.
* Link-time optimization for cross-unit inlining, if a benchmark needs it.
* Splitting a single huge function (the 5000-line `main` still compiles
  serially).
