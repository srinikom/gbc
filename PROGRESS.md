# GBC progress

Last updated: 2026-11-14.

## Milestone status

| # | Milestone | Status |
|---|-----------|--------|
| M0 | Project skeleton | ✅ done |
| M1 | Core language | ✅ done |
| M2 | Ownership analysis | ✅ done |
| M3 | Cleanup (drop elaboration, Drop, defer, abort) | ✅ done (abort superseded by M11) |
| M4 | Verification infrastructure | ✅ done |
| M5 | Performance tracking | ✅ baseline recorded |
| M6 | Slice views (`view[T]`, `mutview[T]`, `copy`) | ✅ done |
| M7 | Closures (`func`, `*func`, function values, deferred literals) | ✅ done |
| M7.1 | Method values (`x.M`, `&x.M`) | ✅ done |
| M8 | Interfaces (owned/borrowed, assertions, type switches, `error`) | ✅ done |
| M9 | Maps (owned `map[K]V`, entry borrows, insertion-order iteration) | ✅ done |
| M10 | Lifetime annotations (`[a lifetime]`, `ref[T, a]`, borrowing structs, `split`) | ✅ done |
| M11 | Panic unwinding (`recover`, cleanup on panic, `-panic=abort`) | ✅ done |
| M12 | Concurrency (goroutines, channels, `select`, `sync.WaitGroup.Go`) | ✅ done |
| M12.1 | Synchronization (`mutex[T]`, `rwmutex[T]`, typed atomics, Send/Sync) | ✅ done |
| M12.2 | Shared ownership (`rc[T]`, `weak[T]`, `cell[T]`, `arc[T]`) | ✅ done |
| M13.1 | Packages (go.mod imports, exported names, package-level variables, init order) | ✅ done |
| M13.2 | Standard library I (`strings`, `strconv`, `math`, `unicode`, `unicode/utf8`, `sort`, `slices`, `errors.Is`) | ✅ done |
| M13.3 | Standard library II (`os`, `io`, `bufio`, `time`, `fmt.Fprint*`) | ✅ done |
| M14 | Go → GBC translator (`gbc translate`, `-clone`, `-rc`) | ✅ done |
| M15 | User-space scheduler (M:N goroutines, `-sched`, `-stack`, `runtime` package) | ✅ done |
| M16 | Labels, `goto`, `fallthrough` | ✅ done |
| M17 | Variadic functions (`...T` views, run-time `fmt` formats, boxed basic values) | ✅ done |
| M18 | Named results (bare returns, deferred calls changing results) | ✅ done |
| M19 | Struct embedding (promoted fields/methods, interface satisfaction) | ✅ done |
| M20 | `defer` in loops and of function values | ✅ done |
| M21 | Generics (type parameters, constraints, inference, `cmp`) | ✅ done |

## Test inventory

* `testdata/run/` — 91 programs, golden stdout, built with the leak check
  (including destructor-order and cleanup-path stress tests, slice views,
  closures, method values, interfaces, errors, maps, lifetimes and borrowing
  structs, 8 runtime panic cases that now unwind, unwinding/recover
  (`recover.go`, `unwind.go`), an unrecovered chained panic, a panicking
  `Drop`, one `// panic: abort` build, and 7 concurrency programs
  `conc_*.go`: channels, scoped goroutines, panics, deadlock, abort),
  4 synchronization programs `sync_*.go` and 4 shared-ownership programs
  `shared*.go` (including a deliberate cycle reported by the leak
  checker), and the standard library (M13.2: `std_math`, `std_utf8`,
  `std_unicode` over every code point, `std_strings`, `std_strconv`,
  `std_sort`, `sort_panic` with destructor counters and a panicking
  comparator, `error_identity`, `const_borrow`, `append_spread`,
  `fmt_quote`; M13.3: `std_os` with descriptor counting across early
  returns, error paths and unwinding, `std_bufio` reading stdin given by
  a `// stdin:` header, `std_time`, `os_exit`, `file_leak`,
  `conc_files`; M14: `fmt_refspace`; M15: 8 scheduler programs
  `sched_*.go`: a 10000-goroutine daisy chain with 1000 rounds of
  scoped goroutines, 40 goroutines recovering panics after parking in
  deferred calls, sleep ordering with one worker, sleep then deadlock,
  a non-yielding spinner on two workers, `runtime.Gosched`/
  `NumGoroutine`/`GOMAXPROCS`, `-stack`, and stack overflow; M16:
  `labels` (gocompat) and `labels_drop`, destructor order on every jump;
  M17: `variadic` (gocompat, including run-time `Printf` formats) and
  `variadic_drop`; M18: `named_results`; M19: `embed` (gocompat) and
  `embed_own`; M20: `defer_loop` (gocompat) and `defer_loop_drop`; M21:
  `generics` (gocompat) and `generics_own`). Fixtures run in a fresh temporary directory and may set
  `// args:`, `// stdin:`, `// env:` and `// stack:`. Every concurrent
  fixture runs on both goroutine runtimes (`-sched=user` and
  `-sched=threads`; `// sched: user` restricts one to the scheduler). 22 are marked `// gocompat` and are also run with the Go
  toolchain to check that GBC's output is identical (`TestGoCompat`).
* Scheduler tests (`internal/driver/sched_test.go`, M15): a seeded
  stress program (`testdata/sched/stress.go`: chains of stages over
  channels of random capacities that yield, sleep, lock and spawn at
  random, a select-based merge, mutex hammering) for 5 seeds on both
  runtimes and 1, 2 and 8 workers, all outputs identical; a goroutine
  blocked reading a pipe on stdin with `GBC_MAXPROCS=1` while main runs
  1000 channel round trips (fails if the system-call handoff is
  removed). Fixtures and scheduler tests also pass under ASan/UBSan and
  TSan, and with `GBC_MAXPROCS` = 1, 2, 3, 4 and 8 (repeated runs).
* Standard-library differential tests (`internal/driver/stdlib_diff_test.go`):
  one generated GBC program per package group applies `strings`/`utf8`,
  `strconv` and `sort`/`slices` to edge cases and seeded random inputs
  (invalid UTF-8, case folding, number syntax incl. underscores and hex
  floats, float bit patterns in every format, NaN ordering, large
  slices), plus `bufio.Scanner` tokenization (4 split functions, 3 chunk
  sizes, token limits) and `time.Duration` formatting/rounding; ~52k
  result lines compared with Go's.
* `testdata/pkgs/` — multi-package programs, each a module with `go.mod`
  (docs/design/0013-packages.md): 7 run programs (`generics`: generic
  functions and types used across packages, compared with `go run`; `sentinels`: sentinel
  errors across packages, `==` and `errors.Is` by identity) (`basic` also compared
  with `go run`; globals with atomics/mutexes and 'static borrows,
  cross-package ownership and lifetimes, exit with a blocked goroutine,
  a panicking initializer) and 6 rejected programs with 51 annotations
  (unexported access, import cycles, unresolvable imports, global type
  rules, writes/moves/mutable borrows of globals, initialization cycles).
* `testdata/fail/` — 59 programs, 543 `// ERROR category "message"`
  annotations covering: use after move (straight-line, branches, loops,
  partial moves, `_ =`), shared/exclusive conflicts, two-phase argument
  conflicts, slice invalidation (element borrows, range loops), returning
  references to locals/owned params/boxes, dangling scopes, temporaries,
  mutability through shared refs, moves out of borrows/indices/Drop types,
  uninitialized refs and Drop types, deferred borrows, unsupported features,
  type errors, recursive types, and an adversarial soundness regression set
  (`adversarial.go`: 16 would-be use-after-free / aliasing programs), and
  slice views (`views.go`, `views_types.go`: growth invalidation, writes
  through shared views, overlapping mutviews, returned views of locals,
  views through boxes/calls/defer, temporaries, type errors), and closures
  (`closures.go`, `closures_types.go`: captured variables used while
  captured, captures outliving their scope, moves out of captures, use after
  moving into an owning closure, recursive closures, calls through shared
  references, returned borrowing closures, type errors), and interfaces
  (`interfaces.go`, `interfaces_types.go`: borrowed interfaces outliving or
  conflicting with their referent, assertions held across reassignment,
  moves into interfaces, mutating calls through shared refs/views/type
  switches, missing methods, wrong receiver kinds, by-value non-Copy
  receivers, plain values without `&`, comparisons, `%w`), and method
  values (`method_values.go`, `method_values_types.go`: receivers used
  while borrowed by a method value, method values outliving the receiver,
  use after moving into `&x.M`, mutating methods through shared refs,
  non-Copy by-value receivers, `Drop`, reference-returning methods,
  method expressions), and maps (`maps.go`, `maps_types.go`: writes,
  deletes and inserts while an entry or range borrow is live, mutable entry
  borrows vs. reads, writes through `ref[map]`, moving values out of
  entries, entry references outliving the map, keys used after being moved
  in, borrowed keys inserted, invalid key types, comma-ok rules, literal
  duplicate keys, `make` arity), and lifetime annotations
  (`lifetime_annots.go`, `lifetime_annots_types.go`: results returning or
  structs storing data of the wrong lifetime, references to callee
  locals stored behind `mut` parameters, lending iterators, borrowing
  structs outliving their data, stores made by calls, `split` overlap,
  Drop of borrowing structs as a use, reference results of closures and
  interface methods, invalid lifetime declarations, borrowing structs in
  slices/maps/boxes/owning closures, lifetime-naming methods as values or
  interface implementations), and panics (`recover_types.go`,
  `unwind_borrow.go`: `recover` outside deferred literals or in functions
  without zero results, values moved before a later panic point that a
  deferred literal uses, borrowing values with `Drop` live at panic
  points), and concurrency (`concurrency.go`, `concurrency_types.go`:
  use after moving into `go` or a send, conflicting `wg.Go` goroutines,
  writes to data a goroutine reads, data or loop/block locals destroyed
  before their WaitGroup, moving a borrowed channel, borrows passed to or
  captured by `go`, borrowed channel elements, WaitGroup misuse), and
  synchronization/shared ownership (`sync.go`, `sync_types.go`,
  `shared.go`, `shared_types.go`: guards escaping or outliving their
  mutex, moving locked mutexes, use after `Unlock`, writes through read
  guards and `rc`/`arc`, moves out of guarded or shared data, borrows of
  shared data outliving the handle, `sync.Mutex`/function atomics,
  wrong guard methods, non-Send/non-Sync values in `go`, channels,
  owning closures, interfaces and `wg.Go`), and the standard library
  (`const_borrow*`, `errors*`, `append_spread*`, `sort_types.go`,
  `sort_borrow.go`: writes through `&"literal"`, non-sentinel error
  globals by value, comparisons of non-error interfaces, `errors.As`,
  non-Copy spreads, read-only/owned arguments to sorts, unordered or
  incomparable element types, by-value comparator parameters, closures
  reading the slice being sorted, `slices.Max` results outliving the
  slice), and I/O (`std_io.go`, `std_io_types.go`: scanners and readers
  outliving or conflicting with their file, closing or moving a borrowed
  file, `Bytes()` across `Scan`, writes/moves of `os` globals, wrapping a
  writer whose `Write` is mutating, `fmt.Fprint*` writer errors).
* Translator (M14, `internal/translate`, docs/design/0016-translator.md):
  18 Go programs in `testdata/translate/` (shapes with value/pointer
  receivers and type switches, word statistics from stdin, a recursive
  descent calculator, game of life on arrays, matrices, closures and
  owning closures, embedded structs, a struct-field `sync.Mutex`,
  package-level mutex/atomics/`init` maps, `RWMutex` with early unlock,
  channel pipelines (`-clone`), an `rc` linked list and a bank with
  shared `*Account` (`-rc`), a generic stack and counter with pointer
  receivers) whose golden translations
  (`.gbc.golden`) compile, run leak-free and print exactly what the Go
  program prints (`TestTranslateRun`; also under ASan/UBSan); 6 reject
  programs with 13 `// CANNOT "message"` annotations at Go positions
  (`TestTranslateFail`); the 22 `// gocompat` fixtures and the 10 Go
  benchmark twins (`TestTranslateCorpus`: 9 translate, `rctree` with
  `-rc`, `tokenize` rejected); 15 mode-inference cases (`TestModes`);
  `FuzzTranslate`.
* Unit tests: ownership predicates, constants, format parsing (types);
  place overlap, NLL acceptance/rejection, branch/loop liveness, diagnostic
  format (borrow); GC-free binary dependencies (driver).
* Robustness: `FuzzCompile` (several runs clean after fixes, last after
  M21: 2.3M executions; the crashes it found in M7 and M21 are kept as a corpus regression in
  `internal/driver/testdata/fuzz`), `TestMutations`
  (every single-line deletion of every fixture).
* Sanitizers: all run fixtures pass under `-fsanitize=address,undefined`
  (`GBC_SANITIZE=1 CC=/usr/bin/gcc go test ./internal/driver -run TestRunFixtures`)
  and ThreadSanitizer (`GBC_SANITIZE=thread`, run under `setarch -R`).

## Performance (2026-11-13, x86-64 Linux, gcc 11 -O2, go1.26.2)

`bench/run.sh` — same source compiled by GBC and by Go; GBC binaries run with
`GBC_LEAKCHECK=1` (any leak would fail the run).

| benchmark | gbc compile (s) | gbc run (s) | go run (s) | gbc max RSS (KB) | go max RSS (KB) | output match |
|---|---|---|---|---|---|---|
| binarytrees | 0.17 | 1.99 | 4.18 | 34048 | 35744 | yes |
| fib | 0.16 | 0.04 | 0.05 | 1280 | 1792 | yes |
| sieve | 0.15 | 0.12 | 0.11 | 20864 | 21888 | yes |
| strings | 0.20 | 0.12 | 0.14 | 12256 | 16120 | yes |
| mergesort (M6, views; Go twin uses sub-slices) | 0.19 | 0.49 | 0.52 | 32640 | 33920 | yes |
| closures (M7, comparator quicksort + generator) | 0.19 | 0.29 | 0.31 | 16896 | 17920 | yes |
| shapes (M8, dynamic dispatch + type switch + errors) | 0.30 | 0.11 | 0.11 | 1664 | 2176 | yes |
| maps (M9, string/int/struct keys, insert/lookup/delete; same source for both) | 0.27 | 0.41 | 0.56 | 58468 | 31616 | yes |
| tokenize (M10, borrowing tokenizer/iterator over a 30 MB buffer; Go twin uses slices/pointers) | 0.20 | 0.36 | 0.47 | 33996 | 108956 | yes |
| parsum (M12, 4 `wg.Go` goroutines borrowing one 5M-element slice; same source) | 0.26 | 0.09 | 0.08 | 40448 | 41472 | yes |
| workerpool (M12, 4 workers, 200k jobs over buffered channels; Go twin without `clone`) | 0.24 | 0.26 | 0.08 | 1408 | 2176 | yes |
| pingpong (M12, 200k round trips over unbuffered channels; Go twin without `clone`) | 0.24 | 2.40 | 0.14 | 1408 | 2048 | yes |
| mutexcount (M12.1, 4 goroutines × 1M increments under one `mutex[int]`; Go twin: `sync.Mutex`) | 0.19 | 0.34 | 0.41 | 1408 | 2176 | yes |
| atomiccount (M12.1, 4 goroutines × 5M `atomic.Int64.Add`; same source) | 0.16 | 0.59 | 0.61 | 1408 | 2176 | yes |
| rctree (M12.2, 1M-node DAG of `rc[cell[Node]]`, 10 mutating traversals; Go twin: `*Node`) | 0.19 | 0.29 | 0.29 | 118500 | 72320 | yes |
| textproc (M13.2, 200k generated lines: `strings.Fields`/`TrimFunc`/`ToLower`, `strconv.Atoi`, word-count map, `sort.Slice`; Go twin borrows nothing) | 0.94 | 0.18 | 0.12 | 38868 | 25032 | yes |
| deferloop (M20, 1M calls × 16 loop defers + 5M calls × 3 static defers; same source) | 0.18 | 0.13 | 4.11 | 1920 | 8288 | yes |
| fileio (M13.3, 1M lines via `bufio.Writer` + `fmt.Fprintf` to a file, then `bufio.Scanner` lines + `strconv.Atoi` and words; Go twin passes readers by value) | 1.05 | 0.50 | 0.40 | 1920 | 7040 | yes |
| generics (M21, heapsort of 1M ints/float64s/named int64s through generic functions, map/filter/reduce with closures, 5M generic `Vec[T]` ops; same source; 2026-11-15) | 0.41 | 0.67 | 0.47 | 29312 | 34560 | yes |

(M12 numbers; GBC binaries use the default unwinding strategy. The
non-concurrent programs are unchanged from M11: they compile without
`GBC_THREADS`. Goroutines are OS threads: data-parallel work matches Go,
while every blocking channel handoff costs a futex wake-up — about 3× Go
for the worker pool and 12–17× for ping-pong, where Go switches
goroutines in user space. M12.1/M12.2 rows: the mutex was first
implemented with strict FIFO handoff and took 35 s on `mutexcount` (a
lock convoy: every acquisition slept and woke a thread); with barging
and brief spinning it is faster than Go. `rctree` runs as fast as Go
with ≈ 1.6× its memory: one block per node with two counts and a cell
flag, plus the per-node slice.)

Binary sizes (bytes). GBC links libc dynamically by default; Go binaries are
static and include the Go runtime (scheduler, GC, type metadata). The
"static stripped" column links glibc statically for a like-for-like
comparison with Go's self-contained executables — almost all of its ~800 KB
is glibc (stdio/printf, locale), not GBC's runtime.

| benchmark | gbc | gbc stripped | gbc static stripped | go | go -s -w |
|---|---|---|---|---|---|
| binarytrees | 21640 | 18568 | 827824 | 2418497 | 1605794 |
| fib | 16864 | 14472 | 823728 | 2405543 | 1597602 |
| sieve | 17392 | 14472 | 823728 | 2405470 | 1597602 |
| strings | 21712 | 18568 | 827824 | 2419481 | 1605794 |
| mergesort | 21744 | 18568 | 827824 | 2405957 | 1597602 |
| closures | 21960 | 18568 | 827824 | 2406413 | 1597602 |
| shapes | 27112 | 22744 | 881104 | 2428671 | 1613986 |
| maps | 22064 | 18568 | 827824 | 2413839 | 1601698 |
| tokenize | 21896 | 18568 | 827824 | 2406174 | 1597602 |
| generics (M21) | 39192 | 34952 | 893392 | 2430863 | 1613986 |
| parsum (M12, pthreads) | 23504 | 18648 | 951832 | 2413884 | 1601698 |
| pingpong (M12) | 23392 | 18648 | 951832 | 2405990 | 1597602 |
| workerpool (M12) | 23576 | 18648 | 951832 | 2406302 | 1597602 |
| mutexcount (M12.1) | 22744 | 18648 | 947736 | 2413386 | 1601698 |
| atomiccount (M12.1) | 22624 | 18648 | 943640 | 2413773 | 1601698 |
| rctree (M12.2) | 21824 | 18568 | 827824 | 2406573 | 1597602 |

Panic strategy (M11): unwinding vs `-panic=abort`, best of 3 runs. The
unwinding cost is the flag test after calls to functions that may panic
and the landing blocks; calls to functions that can never panic are not
tested (`fib` compiles to identical code). Run-time differences are within
0–8%; binaries grow by up to ~4.4 KB.

| benchmark | unwind run (s) | abort run (s) | unwind size | abort size |
|---|---|---|---|---|
| binarytrees | 1.98 | 1.97 | 21640 | 17288 |
| closures | 0.28 | 0.26 | 21960 | 17600 |
| fib | 0.03 | 0.03 | 16864 | 16608 |
| maps | 0.41 | 0.40 | 22064 | 21832 |
| mergesort | 0.48 | 0.48 | 21744 | 17504 |
| shapes | 0.11 | 0.10 | 27112 | 22648 |
| sieve | 0.11 | 0.11 | 17392 | 17152 |
| strings | 0.11 | 0.11 | 21712 | 21400 |
| tokenize | 0.35 | 0.36 | 21896 | 21616 |

Compile pipeline (to C, all run fixtures): `BenchmarkCompile` ≈ 37 ms/op
at M5 (19 fixtures), ≈ 59 ms/op at M7 (22 fixtures, larger), ≈ 63 ms/op at
M8 (24 fixtures); at M9 (29 fixtures) the same machine, noisier that day,
measured ≈ 85 ms for the M8 tree and ≈ 104 ms for M9 — proportional to the
added fixtures; at M10 (32 fixtures) ≈ 125 ms, while the M9 and M10
compilers take the same time on the same 29 fixtures (≈ 101 vs ≈ 106 ms,
within noise). At M11 the compiler is ≈ 10–15% slower on the M10 fixture
set (≈ 107–130 ms for M10 vs ≈ 136–146 ms, 20×3 runs): every panic point
adds unwind edges to the analyses and landing blocks to codegen; all 36
fixtures take ≈ 144–167 ms. At M12 the compiler takes ≈ 161–180 ms on
those 36 fixtures (same range, noise) and ≈ 195–210 ms on all 43; at
M12.2 ≈ 233–250 ms on all 51 fixtures; at M13.2 ≈ 520–620 ms on all 64
fixtures. The growth comes from the standard-library fixtures, each of
which type-checks, borrow-checks and emits the imported `strings`,
`strconv`, `unicode` packages again (no package caching yet); no single
fixture takes more than ≈ 30 ms. The same reason makes `textproc` take
0.94 s to compile. At M13.3 ≈ 900–1000 ms on all 70 fixtures (the M13.2
tree measures ≈ 590–625 ms on the same machine, and the M13.3 compiler
≈ 605–630 ms on the old 64 fixtures, so there is no regression); the six
new fixtures import `os`/`io`/`bufio`/`time`. This benchmark compiles
in one long-running process and spends ≈ 40% of its time in Go's GC
(≈ 24 MB allocated per compile of `std_bufio`, ≈ 350 KB live); the same
fixtures take 5–50 ms each through the CLI. Caching each statement's
access list in the borrow checker (it was rebuilt in every dataflow
pass, the largest allocation site) saved ≈ 6%.

`textproc` (M13.2): user time is on par with Go (0.16 vs 0.14–0.18 s);
wall time is ≈ 1.5× Go's, which overlaps GC work with the program on
other cores. Ablation (removing one call kind at a time) found the
largest cost in `strings.TrimFunc(w, unicode.IsPunct)`: `IsPunct` and the
other less common predicates had no ASCII fast path and binary-searched
their range tables for every rune. The generator now also emits two
128-entry ASCII property tables; this cut `textproc` from 0.20 to 0.16 s
user. `strconv.Atoi` on invalid input allocates 3 times (the `NumError`,
its copied function name and input) vs Go's 2.

`fileio` (M13.3): ≈ 1.25× Go's run time with a quarter of its memory.
The first profile was dominated by `bufio.ScanWords` decoding every byte
with `utf8.DecodeRune` (≈ 60% of samples; Go inlines the ASCII fast
path); `ScanWords` now has an explicit ASCII fast path, which cut the
profiled run time by ≈ 2.7×. The remaining gap is `fmt.Fprintf`
formatting into a fresh string per call and the split function's tuple
result (with an `error` interface) per token. On the
original 19 fixtures the M6 and M7 compilers take the same time (≈ 53 ms per
`emit-c` pass including process start), so the increase is the new fixtures.
Benchmarks are performance evidence only, not evidence of memory safety.

### Translator (M14, 2026-11-14)

`bench/translate.sh` translates the Go twins in `bench/go/` and runs the
result against the hand-written GBC version and Go (GBC binaries with
`GBC_LEAKCHECK=1`):

| benchmark | flags | translate (s) | translated run (s) | hand GBC run (s) | go run (s) | output match |
|---|---|---|---|---|---|---|
| closures |  | 0.07 | 0.28 | 0.28 | 0.32 | yes |
| fileio |  | 0.31 | 0.51 | 0.51 | 0.40 | yes |
| mergesort |  | 0.06 | 0.49 | 0.49 | 0.53 | yes |
| mutexcount |  | 0.11 | 0.33 | 0.30 | 0.59 | yes |
| pingpong |  | 0.07 | 1.52 | 1.81 | 0.14 | yes |
| rctree | -rc | 0.07 | 0.30 | 0.29 | 0.28 | yes |
| shapes |  | 0.10 | 0.11 | 0.10 | 0.11 | yes |
| textproc |  | 0.28 | 0.19 | 0.18 | 0.11 | yes |
| tokenize |  | — | rejected: returns sub-slices/pointers into its buffer | | | |
| workerpool |  | 0.06 | 0.28 | 0.26 | 0.09 | yes |

Translated programs run within noise of the hand-written ones (the
translator inserts the same borrows; extra `clone`s of rc handles and
per-statement cell guards cost little). Translation time is dominated by
the `gbc check` rounds of the repair loop (1–4 rounds here).

### User-space scheduler (M15, 2026-11-14)

Best of 3 wall-clock runs, 8 CPUs; `user` = default (`GBC_MAXPROCS` = 8),
`threads` = `-sched=threads` (the M12 runtime), Go 1.26.

| benchmark | user (s) | threads (s) | go (s) | note |
|---|---|---|---|---|
| pingpong (200k unbuffered round trips) | 0.03 | 1.48 | 0.14 | switch in user space, no futex; 48× faster than threads |
| workerpool (4 workers, 200k jobs) | 0.14 | 0.26 | 0.08 | |
| daisy (20000 live goroutines, 10 passes; new) | 0.31 | 2.13 | 0.10 | RSS 88 MB (threads 183 MB, Go 58 MB) |
| spawn (1000 × 1000 scoped goroutines; new) | 1.2–1.45 | 11.1 | 0.9–1.1 | 0.17 s with 1 worker, 0.43 s with 2 |
| mutexcount (4 × 1M under one `mutex[int]`) | 0.34 | 0.27 | 0.45–0.60 | |
| atomiccount | 0.51 | 0.56 | 0.62 | |
| parsum | 0.08 | 0.08 | 0.08 | |

Worker scaling (ms, best of 3):

| benchmark | 1 worker | 2 workers | 8 workers |
|---|---|---|---|
| spawn | 171 | 433 | 1241 |
| daisy | 193 | 221 | 221 |
| workerpool | 134 | 100 | 139 |
| pingpong | 23 | 29 | 29 |
| mutexcount | 73 | 471 | 240 |

All proposal targets are met (pingpong ≤ 2× Go — it is 4× faster;
workerpool ≤ 0.15 s; spawn and daisy within 3× Go). The single
scheduler lock is the limit for spawn-heavy programs on many workers:
creating and finishing a goroutine takes the lock about four times,
and with 8 workers contending, `spawn` is 7× slower than with one
(per-worker run queues with batch stealing would fix it; recorded in
0017). Two measured fixes went in: caching up to 1024 exited stacks
(with 64, `spawn` remapped 936 stacks per round: 9.4 s on one worker)
and one lock acquisition per `go` statement, plus 400 spins before the
scheduler lock sleeps (spawn on 8 workers 1.74 → 1.24 s).
Non-concurrent programs are unaffected: they compile without
`GBC_THREADS`.

## Known limitations

* Translator (M14): see "Still rejected" in
  docs/design/0016-translator.md — aliasing needs `-clone`/`-rc` (no
  proof that a slice/map clone is exact when neither copy is mutated),
  pointers or sub-slices into storage that outlive a borrow are rejected
  (no translation to lifetime-annotated references yet), no pointer
  identity comparison, WaitGroups only in the `go func(){ defer
  wg.Done() }()` shape, single
  `package main` with standard imports only; `defer w.Flush()` becomes
  explicit flushes that do not run while a panic unwinds; `-rc` cells
  panic at run time on overlapping borrows Go's pointers would allow.

* Generics (M21): see "Limitations" in docs/design/0023-generics.md —
  type parameters cannot be mixed with lifetime parameters and type
  arguments must be owned (no `ref`/`view` type arguments); constraints
  cannot refer to type parameters; no generic function values, generic
  methods or generic aliases. Code over an unconstrained `T` (and over
  `comparable`/`cmp.Ordered`, which include owned strings) must not copy
  `T` values, unlike Go. The generic heapsort benchmark runs ~1.4× Go's
  time: instance code equals hand-written code, and the gap is GBC's
  slice bounds/move bookkeeping in the sift loop.
* Standard library (M13.2): only the functions listed in
  `docs/design/0014-stdlib.md`; calls need explicit borrows
  (`strings.Contains(&s, &"x")`); results are copies (no zero-copy
  substrings); `strconv.FormatFloat` has no `x`/`X` formats, no
  `strconv.Append*`; no `strings.Reader`/`Replacer`, `errors.As`, `Unwrap`
  chains or `%w`; `sort`/`slices` are built-ins (not
  generic library code) and all sorts are stable (Go's unstable sorts may order ties
  differently); `slices.Equal`/`Contains`/`Index` need basic element
  types. `unicode` tables follow the host Go's Unicode version when
  regenerated (`go run ./stdlib/unicode/gen`).
* I/O (M13.3): only the functions listed in
  `docs/design/0015-stdlib-io.md`; no directories, `os.Stat`, `exec`,
  signals, `io.Copy`/`MultiWriter`/pipes, `bufio.ReadWriter`, time
  formatting/zones/timers. Wrappers borrow their stream (shared), so
  writers with a `mut` `Write` (`strings.Builder`, `bufio.Writer`)
  cannot be wrapped; `Scanner.Err()` moves the error; a failed
  `bufio.Writer` returns `ErrWriterFailed` after the first error;
  `File.Write` reports 0 bytes on a partial failure; Linux only (errno
  values and `O_*` flags).
* Compile time: the borrow checker's loan dataflow keeps one loan bitset
  per reference local per block, so its cost grows roughly
  quadratically with the size of one function (a generated 5000-line
  `main` took 4.5 s to check; the same code split into 60 functions,
  65 ms). Very large literal-heavy functions also produce large C files
  (1.5 MB, ~7–11 s with gcc -O1).

* Packages (M13.1): no third-party modules (`require`), vendoring or
  separate compilation (the whole program is one C file); package-level
  variables are read-only (no plain mutable globals even in
  single-threaded programs), cannot have function types or hold interface
  values except at the top level (initialized from a concrete value or
  `errors.New`/`fmt.Errorf`), and cannot use comma-ok initializers;
  diagnostics qualify names by package name only (two packages named
  `util` print alike); globals are not destroyed when other goroutines are
  alive at exit (exit waits up to ~100 ms for running ones when a global
  has a destructor).

* Lifetimes (M10): one loan set per local, so the fields of a borrowing
  struct and the results of one call are not distinguished; a borrowing
  struct may not hold a reference to another borrowing value, nor `func`
  fields or arrays of references; references cannot be stored in slices,
  maps, boxes or owned interfaces; no outlives constraints (`b: a`);
  function types, closures and interface methods always elide lifetimes
  (results borrow from all reference arguments, a closure cannot store
  one captured variable's data into another); methods whose parameters
  name lifetimes cannot be method values or implement interface methods;
  returning a reference obtained through an exclusive field (a lending
  iterator) needs an elided result. Unannotated results still borrow
  from all reference arguments.
* Panics (M11): runtime errors are plain
  `error` values (no `runtime.Error`); `panic` accepts strings, numbers,
  booleans and interfaces only; a panic escaping a `Drop` method always
  aborts; stack overflow is a SIGSEGV; no stack traces. The borrow
  checker treats every call as a possible panic point (a deferred literal
  cannot use a value moved into any later call, even one that never
  panics) — the no-panic analysis is used only by codegen.
* Synchronization (M12.1): no `TryLock`, `sync.Once`, `sync.Cond`,
  `sync.Map`, atomic pointers; guard types cannot be written (no guard
  parameters); `rwmutex` and contended `mutex` paths use the global
  scheduler lock; `wg.Go` captures must be Send and Sync even when only
  exclusively borrowed (conservative).
* Shared ownership (M12.2): no `weak` for `arc`, no pointer identity
  comparison, no unwrapping a unique handle; values that are not Send
  (`rc`, `weak`) cannot be captured by owning closures or stored in
  interface values; destroying very long handle chains can overflow the
  C stack (as for boxes); strong cycles leak (reported by the leak
  checker, never collected).
* Scheduler (M15): x86-64 Linux only (other targets use OS threads);
  cooperative — a goroutine that never blocks, sleeps or calls
  `runtime.Gosched` keeps its worker; at most ~32 000 live goroutines
  with the default `vm.max_map_count` (two mappings per stack); fixed
  stacks (256 KiB default, `-stack`; overflow is a fatal error, not a
  panic); one global scheduler lock (spawn-heavy programs scale badly
  past 2 workers); stdout writes through stdio are not system-call
  handoffs; `runtime.GOMAXPROCS` only queries.
* Concurrency (M12): one global scheduler lock; no timers, `context`;
  `sync.WaitGroup` has only `Go`/`Wait` and must be a local; channels are
  shared only through explicit `clone` (or `ref[chan T]`); a goroutine
  that neither blocks nor exits keeps a `-leakcheck` build from finishing;
  the leak check is skipped when goroutines are still blocked at exit.
* `for i, v := range s` holds a shared borrow of `s` for the whole loop.
* Slice/array elements are treated as one place for overlap (borrowing
  `&s[0]` blocks writes to `s[1]`).
* Destroying very long box chains (e.g. a 10⁶-node linked list) recurses in
  the generated destructor and can overflow the C stack.
* Float `%v` formatting follows Go's shortest-representation rules via
  C's `%e`/`%f`; `%g` with explicit precision uses C semantics.
* Printing a box prints `&value`; Go prints an address for nested pointers.
* Diagnostics for conflicts inside a single statement point at the statement
  start rather than the specific operand.
* Views borrow the whole source slice: two `mutview`s of disjoint halves
  must come from `split`, and `copy(s, s[1:])` is rejected.
* Every `func` value is exclusive (no freely copyable read-only callables);
  recursive closures are rejected.
* Owning closures capture by move/copy, unlike Go's shared variables. Owning method values (`&x.M`) likewise own their receiver (moved or copied); method expressions (`T.M`) are unsupported.
* Unbounded recursion overflows the C stack (SIGSEGV) instead of Go's
  "goroutine stack exceeds limit" fatal error.
* Interfaces: owned interface values of non-basic types need a box
  (`&T{...}`; booleans, numbers and strings box implicitly, M17); only
  `error` values compare (by identity, M13.2); no consuming assertions
  (moving the dynamic value out), no `errors.As`/`%w`; comma-ok assertions are shared-only and need a
  zeroable target; nested
  values inside interfaces print as `&{...}` where Go prints addresses.
* Maps: the borrow checker treats a whole map as one place (two entry
  borrows conflict, even with `ref`s to different keys while one is `mut`);
  no interface keys; no moving a value out of a map; no `delete` during
  `range`; `m[k][i] = x` on a missing key panics with GBC's "mutable borrow
  of missing map key" where Go reports an index error; the in-place
  `m[k] = append(m[k], ...)` form is not recognized for call-expression
  keys; no hash seed (no hash-flooding protection); the `maps` benchmark's
  peak RSS is ~1.8× Go's (dense entry array plus index table, doubled on
  growth).

## Log

* 2026-11-13 — M13.2 standard library I (proposal 0014): packages
  written in GBC under `stdlib/_src` and embedded (`strings` with
  `Builder`, `strconv`, `math`, `unicode` with tables generated from Go's
  package, `unicode/utf8`), `sort`/`slices` as compiler built-ins with
  per-type C helpers (stable merge sort; a panicking comparator stops
  comparisons and the sort finishes as a permutation), `&"literal"`
  borrows of static storage, error identity (`==` on errors, sentinel
  copies, `errors.Is` with the `Is` method protocol, `strconv.NumError`),
  `append(dst, src...)`, `string(view[byte])`, an extern ABI for owned
  `[]byte`/`view[byte]` (adopting buffers as strings without copying).
  Found by the differential tests: `%q` printed invalid UTF-8 as U+FFFD
  and non-printable runes raw (now `strconv.Quote`-exact, with a
  generated `IsPrint` table in the runtime), Go's `Unquote("''")` returns
  `""` without error, and `FormatFloat(…, 'b', …, 32)` must print `±Inf`
  for values that overflow float32. Also: uses of an unresolved import no
  longer cascade "undefined" errors; "value moved here, in a previous
  iteration of the loop" was wrongly reported for two uses in one
  statement; the loan dataflow reuses its state buffers. 12 run fixtures
  (4 gocompat) plus `pkgs/run/sentinels`, 8 fail fixtures (29
  annotations), three differential suites; all run fixtures clean under
  ASan/UBSan and TSan; GC audit extended to the stdlib fixtures (libm,
  `strtod`/`strtof`, `memchr`, `memmove`).

* 2026-11-13 — M13.1 packages: loader (`go.mod`, one package per
  directory, cycle detection), per-package checking with exported-name
  rules, package-level variables lowered as never-destroyed 'static
  references (writes, `mut`, `take` and moves rejected by the existing
  checks with global-specific messages), Go initialization order,
  `init`, reverse destruction at exit, C name prefixes per package,
  unreachable-function elimination; the prelude became a hidden package.
  Fixed on the way: values that cannot hold borrows (a `string` returned
  by a borrowing closure) no longer inherit the closure's loans when
  stored behind a `mut` parameter (false positive); a nil-type crash for
  a second iteration variable in an integer range (found by the fuzzer,
  predates M13).

* 2026-11-13 — M0–M5: frontend, checker, IR, borrow checker, C backend,
  runtime, fixtures, fuzzing, sanitizers, benchmarks. Bugs found by the test
  infrastructure and fixed: stack overflow on self-containing struct types
  (fuzz), missing diagnostic when calling a struct field (fuzz), `_ = x`
  reads invisible to the checker (unit test), empty-string `memcpy(NULL)` UB
  (UBSan), Go float formatting threshold (Go cross-check), slice allocation
  size overflow (review).
* 2026-11-13 — M6 slice views: proposal 0003, `view[T]`/`mutview[T]`
  types, `s[a:b]` / `mut(s[a:b])` borrows with run-time bounds checks,
  coercions (mutview→view, ref/mut of slice→view), implicit mutview
  reborrows, `copy`, `clone(view)`, range/len/index/fmt on views; 2 run and
  2 fail fixtures (34 annotations); mergesort benchmark with a Go twin in
  `bench/go/`. Sanitizer and fuzz runs clean.
* 2026-11-13 — M7 closures: proposal 0004; `func(...)` borrowing closures
  (capture modes inferred from the lifted body), `*func(...)` owning closures
  (`&func`, heap environment destroyed with the value), named functions as
  values, calls of function values, implicit reborrows, deferred literals
  created at exit. Borrow checker: NLL kill rule for overwritten references
  (admits `m = mut(m[i:])`). Fuzzing found a pre-existing crash on calling a
  package name or a no-value call (`fmt()`, `f()()`); fixed with
  diagnostics. 1 run and 2 fail fixtures (30 annotations); callback
  benchmark with a Go twin.
* 2026-11-13 — M8 interfaces: proposal 0005; interface types with `mut`
  markers and embedding, `error`/`any`, owned interfaces from boxes,
  `ref[I]`/`mut[I]` from any implementing place, I→J conversions, dynamic
  dispatch via per-(type, interface) vtables, borrowing assertions,
  comma-ok, type switches (with `nil`, multi-type, default and mutable
  bindings), `errors.New`/`fmt.Errorf` via a GBC source prelude,
  `Error`/`String` printing, `panic(err)`. Lowering: temporaries of
  `if`/`switch` init statements now live to the end of the statement
  (needed for `if v, ok := f().(T); ok`). Fixed a cascading
  "cannot assign bool to invalid type" diagnostic. 2 run fixtures
  (`errors.go` is gocompat and matches Go exactly) and 2 fail fixtures
  (38 annotations); every compiling line-deletion mutant of the new
  fixtures produces valid C; sanitizer and 2-minute fuzz runs clean;
  dispatch benchmark at parity with Go.
* 2026-11-13 — M7.1 method values: proposal 0006; `x.M` lowers to a
  borrowing closure whose thunk (`T.M-fm`) calls the method or dispatches
  through the interface; `&x.M` is an owning closure holding the receiver.
  While designing it, found and fixed closures capturing an interface
  variable (the capture parameter used the `{data, vt}` borrowed-interface
  representation while the environment held a pointer, so the generated C
  did not compile). Added an `&x.M` hint when a method value
  is assigned to a `*func`. 1 run and 2 fail fixtures (16 annotations);
  sanitizer and fuzz runs clean.
* 2026-11-13 — M9 maps: proposal 0007; owned `map[K]V` (moved, `clone`
  deep-copies, destroyed with its entries), hashable keys, nil maps,
  `make`, literals, `len`, `delete`, comma-ok (`v, ok := m[k]`,
  `r, ok := &m[k]`), entry borrows `&m[k]` / `mut(m[k])` checked as loans
  on the map, inserts/op-assign/`++` and same-key in-place `append`,
  `range` / `range mut(m)` in insertion order, Go-identical sorted `fmt`
  output. Runtime: dense entry array + open-addressing index in generated C
  over `gbc_alloc`. Bugs found on the way: `t := s; s = append(s, 2)` was
  not reported as a use after move (append-in-place is now an update);
  returning a reborrow through a `ref[map]` parameter was a false
  positive; fuzzing found two pre-existing crashes (`fmt--`, `make.A()`:
  package and builtin names used as operands reached IR undiagnosed), fixed
  by reporting them where the name is resolved, and assignments to
  non-addressable names now say "cannot assign to". 2 run fixtures
  (`maps.go` is gocompat and matches Go exactly), 2 panic fixtures, 2 fail
  fixtures (41 annotations); all 113 compiling line-deletion mutants of the
  map fixtures produce valid C; sanitizer and 2.5-minute fuzz runs clean;
  `maps` benchmark ≈ 1.35× faster than Go.
* 2026-11-13 — M10 lifetime annotations: proposal 0008; `[a lifetime]`
  parameters on functions and structs (methods take them from the
  receiver type), `ref/mut/view/mutview[T, a]`, borrowing structs with
  reference fields (Copy rules, `Drop` allowed — destruction counts as a
  use), multiple reference results, `split(v, i)`, and reference results
  for function types, literals and interface methods (elided lifetimes).
  Borrow checker: loans for every local whose type holds references, inner
  loans for references to borrowing values, parameter origin pseudo-loans
  checked at returns and at stores behind `mut` parameters, call-site
  provenance and store effects derived from callee signatures, and a
  flow-insensitive points-to relation so stores through references reach
  the owner. Found while reviewing: reborrowing through an exclusive
  reference field must keep the outer reference borrowed (otherwise a
  lending iterator could hand out aliasing `mut` references) — fixed and
  covered by fixtures; boxes of borrowing structs and owning method values
  over borrowing receivers were not rejected — fixed. All pre-M10
  fixtures unchanged except the "not supported yet" expectations M10
  lifts. 3 run fixtures and 2 fail fixtures (50 annotations); all 112
  compiling line-deletion mutants of the new run fixtures produce valid C;
  sanitizer and 2.5-minute fuzz runs clean; `tokenize` benchmark ≈ 1.35×
  faster than Go with a third of its peak memory.
* 2026-11-13 — M11 panic unwinding: proposal 0009. IR landing blocks per
  number of registered deferred calls (run deferred calls, destroy every
  owned local, `Resume`), unwind targets on blocks, `DeferMark`s around
  deferred calls; `ir.MayPanic` defines panic points for the borrow
  checker (unwind edges for init/loan/liveness analyses, `Drop` of
  borrowing values as a use where they may be initialized) and codegen.
  `recover` (deferred literals only; zero-valued results), runtime errors
  recovered as `error` values with Go's messages, Go-style chained
  messages, `fmt` catching `String`/`Error` panics, `-panic=abort` as a C
  compile-time switch. Found on the way: deferred literals run at an early
  return before their `defer` statement read uninitialized captures
  (latent since M7; only lowered defers run now); comparing with `go run`
  showed a recovering function must return the results its `return`
  already set, and that a recovered panic discards the panics it
  replaced; a value destroyed on a failed check ran its `Drop` with the
  panic flag set (cleanup now clears it); LeakSanitizer found `fmt`'s
  buffer leaking when an operand check failed. Decision change: a panic
  escaping `Drop` aborts in every context, not only while unwinding
  (documented in 0009). 4 run fixtures (`recover.go` gocompat, identical
  to Go), 2 fail fixtures (13 annotations); all 337 compiling
  line-deletion mutants of the new and defer/closure/interface fixtures
  produce valid C; sanitizer and fuzz runs clean; unwinding costs 0–8% vs
  `-panic=abort`.
* 2026-11-13 — M12 concurrency: proposal 0010 (Send = holds no borrow;
  all types Sync; owned channel handles with explicit `clone`; scoped
  goroutines via Go 1.25's `sync.WaitGroup.Go`, replacing the
  `sync.Scope(func(s ref[sync.Scope]) {...})` API first proposed because
  it is the same code Go already accepts). Checker, IR (`Go`, `WGWait`,
  `Select`, channel builtins, spawn closures with per-capture copy/move),
  borrow checker (WaitGroups hold their goroutines' loans; landing blocks
  destroy WaitGroups first), codegen and a pthread runtime (wait queues,
  `select`, deadlock detection, per-thread panic and allocation state,
  leak-check quiescence). Found on the way: a codegen crash on `select`
  send cases (internal error found by the first gocompat fixture); a
  racy fixture (a deferred send woke `main` before the goroutine
  finished unwinding) — rewritten with `wg.Wait()`; a bounded spin before
  parking made ping-pong 3–4× slower under the global lock and was
  reverted. 7 run fixtures (`conc_gocompat.go` identical to `go run`),
  2 fail fixtures (37 annotations) plus unsupported-feature updates;
  run fixtures pass 30× repeated, under ASan/UBSan (10×) and TSan (10×,
  new `-tsan` / `GBC_SANITIZE=thread`); `TestNoGCDependencies` links a
  concurrent program (libc + pthreads only); 150 s fuzz run clean (3.3M
  executions); `TestMutations` clean.
* 2026-11-13 — M12.1 synchronization and M12.2 shared ownership:
  proposals 0011 and 0012, implemented with the defaults agreed with the
  user (owning `mutex[T]` with guards and `g.Unlock()`, no poisoning,
  Go's typed atomics, `sync.Mutex` rejected; `rc`/`weak`/`cell`/`arc`,
  cycles leak and are reported). Send and Sync are now computed
  structurally and checked at `go` operands, channel elements, owning
  closure captures, interface conversions and `wg.Go` captures (new
  `send` diagnostic category). Guards and handles are `T*` into their
  mutex/cell/block, so the borrow checker and codegen treat them like
  boxes (borrowing through them borrows the guard or handle). Found on
  the way: the strict-FIFO mutex convoy (above, replaced); an M12
  fixture race (`conc_channels`: a `go` argument destroyed after `main`
  was signalled) that showed up once in a full run; LeakSanitizer
  reports the deliberate cycle fixture first, so the harness disables it
  for fixtures expecting GBC's own status 3; destroying a
  million-handle chain overflows the C stack (known limitation, bench
  uses log-depth sharing). 8 run fixtures (atomics identical to
  `go run`), 4 fail fixtures (61 annotations); 30× repeated runs,
  ASan/UBSan and TSan clean; GC-free audit covers mutex and
  shared-ownership programs; 150 s fuzz run clean (2.6M executions);
  `TestMutations` clean.
* 2026-11-13 — M13.3 standard library II: proposal 0015, implemented.
  `os` (files own their descriptors and close on destruction, `PathError`
  with `Is` through the errno, `Args`, `Exit`, environment), `io`
  (`Reader`/`Writer` over views, `EOF`, `ReadAll`), `bufio` (borrowing
  `Scanner`/`Reader`/`Writer`; split functions return token ranges),
  `time` (Go's `Duration` formatting, monotonic `Time`, `Sleep`),
  `fmt.Fprint*` to borrowed writers. The runtime records `argv`, counts
  descriptors for `-leakcheck` and implements `os.Exit` without cleanup.
  Found on the way: typed constants of defined types (`const E Errno = 2`)
  were rejected; package-qualified functions could not become owning
  closures; `go vet` failed on the M13.2 `textproc` benchmark (missing
  `//go:build ignore`). 6 run fixtures (`std_time` identical to
  `go run`), 2 fail fixtures (14 annotations), differential scanner and
  `Duration` tests; ASan/UBSan and TSan clean; GC audit covers the I/O
  programs (libc `open`/`read`/`write`/`close`/`unlink`/
  `clock_gettime` only); 150 s fuzz run clean (2.36M executions).
  `fileio` benchmark added (≈ 1.25× Go after an ASCII fast path in
  `ScanWords`).
* 2026-11-14 — M14 Go → GBC translator: proposal 0016, implemented as
  `gbc translate [-o dir] [-clone] [-rc] [-partial]`. Type-checks the Go
  program with `go/types`, infers parameter/receiver/range modes by a
  fixed point over the package, rewrites by offset-preserving source
  edits (diagnostics map back to Go positions), and runs GBC's own
  checker in a repair loop (exact clones of strings, string/Copy
  aggregates, channels and rc handles; `-clone` for the rest, each
  reported; `-rc` turns aliased `*T` into `rc[cell[T]]`). Patterns: sort
  comparators, `wg.Add`+`go func(){defer wg.Done()}` → `wg.Go`,
  struct/local/package `sync.Mutex`/`RWMutex` → `mutex[T]`/`rwmutex[T]`
  with guards (early unlocks, accesses outside regions lock per
  statement), int/bool globals → atomics, `init`-filled globals →
  initializer functions, interface boxing, owning closures, variadics,
  embedded fields, `defer f.Close()`/`w.Flush()`, stdlib pointer types.
  Found on the way: `fmt.Sprint` treated a `ref[string]` operand as a
  non-string when inserting spaces (fixed in codegen; `fmt_refspace`
  fixture); nondeterministic temporaries from map iteration (fixed: all
  generation in source order, checked by repeated translation). 14
  translated programs match `go run` (also under ASan/UBSan), 6 reject
  fixtures (15 annotations), corpus of 17 gocompat fixtures and 10
  benchmark twins, 150 s `FuzzTranslate` clean (≈ 400k inputs).
  Translated benchmarks run at parity with the hand-written GBC
  versions.
* 2026-11-14 — M15 user-space scheduler proposed
  (docs/design/0017-scheduler.md): M:N goroutines on worker threads with
  assembly context switches, guarded mmap stacks, per-goroutine panic
  state, work stealing, timers, syscall handoff, sanitizer fiber
  annotations; four implementation steps; decisions listed in PLAN.md.
* 2026-11-14 — M15 user-space scheduler implemented: M:N goroutines on
  `GBC_MAXPROCS` workers (assembly switch, guarded mmap stacks with an
  overflow diagnostic, runnext + global queue, spinning workers, timer
  heap for `time.Sleep`, system-call handoff for `os` I/O, unchanged
  deadlock detection), `-sched=threads` kept, `-stack`, `runtime`
  package (`Gosched`, `NumGoroutine`, `GOMAXPROCS`). TSan found that
  thread-local panic state is unsound once goroutines migrate (cached
  TLS addresses); per-goroutine state now sits behind a volatile-read
  thread pointer. 8 new fixtures, seeded stress and blocking-read tests,
  both runtimes in every concurrent fixture, ASan/UBSan and TSan clean.
  pingpong 1.48 → 0.03 s (Go 0.14), workerpool 0.26 → 0.14 s.
* 2026-11-14 — M16 labels (proposal 0018): labeled `break`/`continue`,
  `goto` and `fallthrough` with Go's static rules (label pass per
  function body; label-aware terminating statements); jumps destroy the
  locals of the scopes they leave (scope chains recorded at labels and
  gotos, trampolines for forward gotos); defers in `goto` loops rejected
  until M20. Fixtures: `labels` (matches Go), `labels_drop`,
  `fail/labels_types`, `fail/labels`; the translator passes `goto`
  through.
* 2026-11-14 — M17 variadic functions (proposal 0019): `...T` parameters
  are shared views of the arguments (a temporary array for `f(a, b)`,
  a borrow for `f(s...)`); variadic methods, literals and function
  types; `go`/`defer` of variadic calls rejected. Booleans, numbers and
  strings box implicitly into interfaces. `fmt` accepts run-time formats
  and `args...` spreads, formatted by a runtime implementation of Go's
  rules (MISSING/EXTRA/bad verb). The translator keeps read-only
  variadic parameters as `...T` and stops generating `_box_T` helpers.
  Fixtures: `variadic` (matches Go), `variadic_drop`, three fail files,
  translator corpus entry.
* 2026-11-15 — M18 named results (proposal 0020): body variables,
  zero-initialized when possible; `return x, y` assigns them, deferred
  calls run, then they move into the result (also on recovery); bare
  returns with Go's shadowing rule; a clear diagnostic for a named
  result without a zero value left unassigned. Fixtures:
  `named_results`, two fail files, translator corpus entry `named`.
* 2026-11-15 — M19 struct embedding (proposal 0021): embedded `T`, `*T`
  (box) and interface fields; Go's depth and ambiguity rules; promoted
  selectors rewritten to explicit field paths, so borrows and moves are
  checked on the embedded field only; interface satisfaction, method
  values and `fmt` `Error`/`String` through promoted methods (method
  table trampolines follow the path, nil boxes panic as in Go); `Drop`
  never promoted. The translator keeps embedding as written. Fixtures:
  `embed` (matches Go), `embed_own`, two fail files, translator corpus
  entry `embed`.
* 2026-11-15 — M20 deferred calls in loops (proposal 0022): functions
  with a defer in a `for`/`range` or `goto` loop keep all their deferred
  calls in one run-time list (byte stack of tagged records), drained in
  LIFO order at every exit and while unwinding; other functions keep the
  static flags. Drain branches are pruned by reachability from the
  pushes. The list local holds the recorded arguments' loans, so
  repeated exclusive borrows, borrows of body variables and moves in a
  loop are rejected; diagnostics name the deferred call. Function values
  can be deferred (moved in). `gbc ir` now prints the IR even when
  borrow checking fails. Fixtures: `defer_loop` (matches Go),
  `defer_loop_drop`, `fail/defer_loop`; benchmark `deferloop` (Go is
  ~30× slower here: a heap defer record per loop defer).
* 2026-11-15 — M21 generics (proposal 0023): generic functions and
  types (Go syntax, methods with receiver type parameters), constraints
  `any`, `comparable`, new `copyable`, type sets with `~`, method
  elements and combinations; type arguments must be owned types;
  inference from arguments (untyped constants default, partial explicit
  lists); monomorphization by cloning the declaration's syntax per
  instance. Each generic declaration is checked once with archetypes (an
  unconstrained `T` may have a destructor: no copies, no zero value), so
  errors are reported at the definition and instances of a failing
  declaration are not re-checked; errors in instances name the
  instantiation. New stdlib `cmp` (`Ordered`, `Less`, `Compare`).
  Cross-package generics. Translator: type parameters kept, borrows
  inferred for generic parameters, instance calls adapted from the
  generic declaration. Also: uninitialized values of types without a zero
  value get a specific diagnostic; `take`/`clone` hints only when those
  exist; `fmt` of recursive types no longer overflows the checker's stack
  (found by `FuzzCompile`). Fixtures: `generics` (matches Go),
  `generics_own`, `pkgs/run/generics` (matches Go), two fail files,
  translator corpus entry `generics`; benchmark `generics`.
* 2026-11-15 — Design-doc audit: all of docs/design checked against the
  compiler (examples compiled, quoted diagnostics compared); stale
  limitations, messages and names fixed. Compiler fixes it found: an
  early bare return of an unassigned named result now says so (it
  reported a move "in a previous iteration of the loop"); the result of
  calling a borrowing closure parameter can be returned (it borrows the
  closure's captures, which live in the caller; the call stays an
  exclusive use); `gbc build`/`run` warn about functions with frames over
  ¼ of the goroutine stack that run on goroutines (promised by 0017);
  `fmt.Println(x, xs...)` reports one error instead of two. Fixtures:
  `closure_param_refs` (run and fail), additions to `fail/named_results`
  and `fail/variadic_types`; unit test `TestLargeGoroutineFrames`.
