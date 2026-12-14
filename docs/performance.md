# Performance

Benchmark results (moved from PROGRESS.md on 2026-11-16). `make bench` runs
`bench/run.sh`; record new results here with the date, the commit and the
machine, and keep earlier rows when they show a trend. Benchmarks are
performance evidence only, not evidence of memory safety.

## Re-run on a quiet machine (2026-12-11, 6118031f)

The November tables below were re-measured on main at 6118031f, x86-64
Linux, 8 CPUs, gcc 11.4, go1.26.2, with nothing else running (load
average 0.2-1.0). `bench/run.sh` was run once (every output matches Go;
its single runs vary, e.g. mutexcount 0.16-0.40 s), then the programs
below were run 5 times each, alternating GBC and Go, built as
`bench/run.sh` builds them (`gbc build -lang=gbc -gbc-syntax -release`,
Go twins from `bench/go/`). Median wall time in seconds:

| benchmark | GBC | Go | GBC / Go | GBC range | Go range |
|---|---|---|---|---|---|
| binarytrees | 2.074 | 3.993 | 0.52 | 2.060-2.091 | 3.776-4.226 |
| tokenize | 0.365 | 0.484 | 0.75 | 0.360-0.366 | 0.459-0.498 |
| maps | 0.385 | 0.569 | 0.68 | 0.383-0.420 | 0.564-0.592 |
| fib | 0.029 | 0.053 | 0.56 | 0.029-0.033 | 0.052-0.053 |
| textproc | 0.179 | 0.122 | 1.46 | 0.172-0.181 | 0.121-0.133 |
| pingpong | 0.046 | 0.161 | 0.29 | 0.044-0.061 | 0.142-0.184 |
| fanin | 0.195 | 0.403 | 0.48 | 0.190-0.199 | 0.244-0.540 |
| mutexcount | 0.232 | 0.510 | 0.46 | 0.223-0.303 | 0.453-0.534 |
| spawn | 0.583 | 0.992 | 0.59 | 0.538-0.878 | 0.768-1.093 |
| workerpool | 0.072 | 0.084 | 0.86 | 0.072-0.078 | 0.081-0.090 |
| daisy | 0.199 | 0.105 | 1.91 | 0.195-0.213 | 0.100-0.110 |
| goexit | 0.498 | 0.119 | 4.19 | 0.493-0.499 | 0.118-0.121 |

Max RSS (KB, `bench/run.sh`): binarytrees 34 048 vs 35 944, tokenize
34 152 vs 101 976, maps 58 604 vs 31 872, daisy 90 240 vs 58 240,
goexit 130 956 vs 87 680. Within run-to-run noise of the November
numbers except goexit (now 4.2x Go on this host, Linux 6.8 with
`mprotect` guards; see "Goroutine stack reuse" for the guest numbers).

Same day and machine:
- `bench/http/httphello.go` (4 keep-alive clients, 80 000 requests),
  `gbc build -release` vs `go build`, 3 alternating runs: GBC 0.92-0.93 s
  (about 87 000 requests/s, max RSS 2 176-2 304 KB), Go 1.03 s (about
  78 000 requests/s, 14 436-15 212 KB). The 2026-12-05 run (60 000 vs
  30 000) was on a loaded machine; quiet, GBC is about 12% ahead.
- Hello world (`fmt.Println`, `-release`), 400 interleaved runs, median
  wall time including process creation: GBC 0.66 ms, Go 1.63 ms.
- `gbc build` of a program importing `html` (debug build, library
  cached): 12.0 s the first time, 0.37-0.41 s when rebuilt (object cache).

## Benchmarks vs Go (2026-11-13, x86-64 Linux, gcc 11 -O2, go1.26.2)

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

M24 (borrowing generics, 2026-11-16), compared with the M23 compiler
(d6b924d) on the same machine: `bench/generics.go` compiles to identical
C, the binary is the same size (39432 bytes) and runs in 0.64–0.67 s with
both (5 runs each); `gbc emit-c` over the 100 M23 run fixtures takes
≈ 0.70 s with both (3 runs each); `BenchmarkCompile` takes 1.28–1.32 s/op
on M23's 100 fixtures and 1.24–1.36 s/op on M24's 103 (10×3 runs). No
regression.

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

## Compile time (M26, 2026-11-17, 832facb)

`gbc build` after M26 (docs/design/0027-build-cache.md), best of 3
seconds, gcc 11.4, 4-core/8-thread i7-4770HQ. Cold: empty object cache;
warm: the runtime and stdlib objects cached (a rebuild after editing the
program); `-release`: the whole program as one C file (no cache, no
jobs), which equals the T1 build below.

| program | cold, 1 job | cold, 8 jobs | warm, 1 job | warm, 8 jobs | -release |
|---|---|---|---|---|---|
| atomiccount | 1.22 | 0.73 | 0.11 | 0.11 | 0.40 |
| binarytrees | 0.72 | 0.26 | 0.12 | 0.12 | 0.20 |
| closures | 0.74 | 0.26 | 0.14 | 0.14 | 0.19 |
| daisy | 1.22 | 0.73 | 0.12 | 0.12 | 0.48 |
| deferloop | 0.71 | 0.26 | 0.11 | 0.11 | 0.20 |
| fanin | 1.23 | 0.73 | 0.11 | 0.11 | 0.46 |
| fib | 0.71 | 0.26 | 0.12 | 0.12 | 0.15 |
| fileio | 2.24 | 0.63 | 0.46 | 0.45 | 1.22 |
| generics | 0.90 | 0.32 | 0.30 | 0.30 | 0.48 |
| maps | 0.78 | 0.26 | 0.19 | 0.19 | 0.26 |
| mergesort | 0.73 | 0.26 | 0.13 | 0.13 | 0.18 |
| mutexcount | 1.23 | 0.72 | 0.11 | 0.11 | 0.43 |
| parsum | 1.24 | 0.73 | 0.13 | 0.14 | 0.50 |
| pingpong | 1.22 | 0.72 | 0.12 | 0.12 | 0.46 |
| rctree | 0.74 | 0.26 | 0.14 | 0.14 | 0.18 |
| shapes | 0.89 | 0.29 | 0.23 | 0.23 | 0.45 |
| sieve | 0.68 | 0.26 | 0.09 | 0.09 | 0.14 |
| spawn | 1.23 | 0.72 | 0.12 | 0.12 | 0.44 |
| strings | 0.72 | 0.26 | 0.13 | 0.12 | 0.20 |
| textproc | 1.90 | 0.62 | 0.48 | 0.47 | 1.09 |
| tokenize | 0.74 | 0.26 | 0.14 | 0.14 | 0.19 |
| workerpool | 1.24 | 0.73 | 0.13 | 0.13 | 0.48 |
| bigfunc short (generated) | 1.11 | 0.50 | 0.51 | 0.47 | 0.51 |
| bigfunc long (generated) | 1.13 | 0.56 | 0.52 | 0.48 | 0.51 |

Bars (M26 plan, revised by its plan changes): textproc warm ≤ 0.5 s
(0.47 s) and cold with 8 jobs ≤ 0.65 s (0.62 s; median of 15 builds
0.636 s); fib warm ≤ 0.12 s (0.12 s; best of 15, 0.114 s).
A warm build is the program's own units plus the link: ~0.1 s for a
small program (fib: its unit 0.075 s, of which the 74 KB shared header
parses in 0.03 s; link 0.03 s). Cold builds of concurrent programs take
0.73 s with 8 jobs: the scheduler and channel code stay together in
the last runtime part (`rt#3`) so calls among them remain inlinable,
and that part is the critical path. The generated big functions are
dominated by their single package unit, which compiles serially.

`go test ./internal/driver -count=1`: 143.5 s at T1 (6514492); 262.5 s
just before the cache (56cbb23, more tests and fixtures since T1); 211 s
with the per-run cache (50f3d84, 434 s user).

### Borrow checking scale (M37 T6 finding, 2026-11-21)

Borrow checking is super-quadratic in the number of loops containing
borrows in one function: 400 loops of `g(&v, &v)` take 2.7 s; the
`TestStdDifferentialFmt` program called through function values takes
16 s and 11 GB, so `TestStdDifferentialFmt/values` omits the 260-loop
constant-format sample. Not yet planned.

## Compile time (M26 T1 baseline, 2026-11-16, 6514492)

Where `gbc build` spends its time, best of 3, gcc 11.4 on 8 CPUs.
`gbc` = `gbc emit-c` (parse, type and borrow check, C generation,
process start); `gcc -O2` = the C compiler alone on that file with the
driver's flags; `gbc build` = both. The two generated programs
(`python3 bench/bigfunc_gen.py short|long`) are one 5000-line function
with 1250 references, short-lived or all live to the end.

| program | gbc (s) | C (KB) | gcc -O2 (s) | gbc build (s) |
|---|---|---|---|---|
| atomiccount | 0.00 | 123 | 0.42 | 0.42 |
| binarytrees | 0.00 | 126 | 0.19 | 0.19 |
| closures | 0.01 | 132 | 0.21 | 0.21 |
| daisy | 0.00 | 125 | 0.48 | 0.48 |
| deferloop | 0.01 | 134 | 0.21 | 0.21 |
| fanin | 0.00 | 124 | 0.47 | 0.47 |
| fib | 0.00 | 121 | 0.17 | 0.17 |
| fileio | 0.06 | 357 | 1.09 | 1.17 |
| generics | 0.01 | 165 | 0.43 | 0.44 |
| maps | 0.01 | 136 | 0.29 | 0.29 |
| mergesort | 0.01 | 131 | 0.20 | 0.21 |
| mutexcount | 0.00 | 124 | 0.44 | 0.45 |
| parsum | 0.00 | 127 | 0.51 | 0.50 |
| pingpong | 0.00 | 124 | 0.47 | 0.49 |
| rctree | 0.01 | 128 | 0.21 | 0.22 |
| shapes | 0.01 | 143 | 0.41 | 0.42 |
| sieve | 0.00 | 123 | 0.16 | 0.17 |
| spawn | 0.00 | 126 | 0.45 | 0.45 |
| strings | 0.00 | 125 | 0.24 | 0.25 |
| textproc | 0.05 | 279 | 0.99 | 1.03 |
| tokenize | 0.01 | 133 | 0.21 | 0.22 |
| workerpool | 0.00 | 127 | 0.49 | 0.49 |
| bigfunc short (generated) | 0.07 | 585 | 0.43 | 0.51 |
| bigfunc long (generated) | 0.26 | 573 | 0.26 | 0.52 |

gcc takes 95–100% of every build. The runtime headers alone are ~120 KB
of C compiled into every program (`fib`'s whole file is 121 KB); the
programs with threads (`pingpong`, `spawn`, …) take 0.45–0.5 s because
the scheduler and synchronization runtime come in, and those importing
`os`/`bufio`/`strings` (`fileio`, `textproc`) about 1 s. The borrow
checker is cheap even on one huge function: 0.07 s with short-lived
references, 0.26 s when all 1250 are live to the end (the earlier
"4.5 s for a generated 5000-line main" in docs/limitations.md was
measured before M11–M13's checker changes and is stale).

## Translator (M14, 2026-11-14)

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
| tokenize |  | 0.07 | 0.35 | 0.35 | 0.48 | yes |
| workerpool |  | 0.06 | 0.28 | 0.26 | 0.09 | yes |

Translated programs run within noise of the hand-written ones (the
translator inserts the same borrows; extra `clone`s of rc handles and
per-statement cell guards cost little). Translation time is dominated by
the `gbc check` rounds of the repair loop (1–4 rounds here). The `tokenize` row was
measured on 2026-11-16 (M23, 0025): it translates since M23 to the same
program as the hand-written `bench/tokenize.go` and runs as fast (0.35 s
both; target: within 10%); the other rows are from M14.

## User-space scheduler (M15, 2026-11-14)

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

### Time zones (M39 T1, 2026-11-21)

One `t.Add(d).Hour()` per iteration, 20M iterations, -O2 (the same
program in Go; 0035 implementation notes):

| | GBC | Go |
|---|---|---|
| UTC | 18-19 ns | 13 ns |
| loaded zone, instants near load time | 76 ns | 13 ns |
| loaded zone, instants over 231 days | 82 ns | 29 ns |

A loaded zone's lookup takes the zone table's read lock (`rwmutex`,
about 32 ns uncontended: two round trips through its internal spinlock)
plus the lookup; UTC needs no lookup. The alternative, a counted
handle in every `Time`, costs 13.5 ns per `Time` copy (`arc` clone and
drop) and makes `Time` non-Copy. Possible improvement: a lock-free read
path for published zones (the table only grows; entries never change).


### Timers and context (M39 T4-T5, 2026-11-22)

Timers are entries of the scheduler's existing timer heap (no goroutine
per timer); the only cost added to programs without timers is one
pointer test when a channel handle is dropped (`c->timer`). Channel
benchmarks before and after T4, 5 runs each (`-release`): pingpong,
fanin, spawn, daisy and workerpool within run-to-run noise (fanin
medians 0.183 vs 0.189 s). Interface type descriptors gained an `eq`
function for comparable dynamic types (context keys): one small helper
per such type that becomes an interface value.

### Per-package headers only (M54, 2026-12-05)

Baselines (T1): the module part of `bench/buildtime.sh` (50-package
module, medians of 3) with gbc at 74df17d (before M51) and at e2cf067
(M51 shipped), in one run so both see the same load. The machine was
shared with other jobs (load average 4 to 8 on 8 cores), so the wall
times are noisier than M51 T13's; a second run at load 11 to 24 was
discarded (74df17d's body edit took 22.6 s). Total CPU time (user +
system, `/usr/bin/time`) of one cold build is steadier under load.

| program | gbc | cold (s) | warm (s) | body edit (s) | API edit (s) | cold CPU (s) |
|---|---|---|---|---|---|---|
| 50-package module | before M51 (74df17d) | 6.04 | 4.69 | 5.79 | 5.39 | 33.8, 34.6 |
| 50-package module | M51 (e2cf067) | 7.00 | 1.06 | 1.63 | 7.24 | 43.5, 43.7 |

After T2–T3 (T4, d61f3b7), cold builds with an empty object and
lowering cache, the three gbc versions interleaved, 3 runs each for the
module and 1 for the instance program (`bench/instances_gen.py`, 3,002
instances), load average 13 to 33. Total CPU is user + system of gbc
and its children; C compiler CPU is the sum over each `cc` call (a
`CC` wrapper running `/usr/bin/time`). Medians:

| program | gbc | wall (s) | total CPU (s) | C compiler CPU (s) | `cc` calls |
|---|---|---|---|---|---|
| 50-package module | before M51 (74df17d) | 9.16 | 33.8 | 30.6 | 58 |
| 50-package module | M51 (e2cf067) | 10.58 | 41.1 | 35.3 | 160 |
| 50-package module | M54 | 9.57 | 37.0 | 31.7 | 160 |
| 3,002 instances | before M51 (74df17d) | 64.7 | 181.7 | 163.7 | 31 |
| 3,002 instances | M51 (e2cf067) | 78.5 | 207.3 | 180.2 | 47 |
| 3,002 instances | M54 | 159.4 | 196.0 | 162.7 | 44 |

At this load wall times say little (the instance program's M54 wall
time doubled while its CPU fell; 74df17d's module wall times ranged
6.6–11.1 s). By CPU, M54 removes about half of M51's cold-build
regression on the module (+22% → +9% total CPU over 74df17d) and all of
it in the C compiler on the instance program. The C compiler's CPU on
the module is within 4% of 74df17d's with three times the units; the
rest of the gap is in gbc itself (total minus compiler CPU: 74df17d
about 3 s, M51 and M54 about 5–6 s: the front end is 0.4–0.75 s slower
than at 74df17d on this module, the rest is the tree, its cache keys
and build files; not profiled further). Whether the module's cold
build is wall-clock faster than before M51 could not be shown on this
machine: the full `bench/buildtime.sh` run (all bench programs, 01:48
to 02:09, load 22–50) gave cold module medians of 18.5 s (74df17d),
12.8 s (M51) and 19.2 s (M54), and warm 12.4, 2.5 and 1.5 s, swings of
2–3× between runs of the same binary. Warm and body-edit builds keep
M51's gains; an exported-type edit now recompiles only the changed
package, its importers and their importers.

Quiet-machine re-run (2026-12-05 09:29–09:45, load 2–4,
`RUNS=5 bench/buildtime.sh` with all four binaries in one run, medians
of 5; "main" is e769c3f, after M34, M42 and the rest of the queue):

| 50-package module | cold (s) | warm (s) | body edit (s) | API edit (s) |
|---|---|---|---|---|
| 74df17d (before M51) | 5.83 | 4.40 | 6.00 | 5.78 |
| e2cf067 (M51) | 6.89 | 1.38 | 1.71 | 7.10 |
| c396d52 (M54) | 6.51 | 0.92 | 1.51 | 4.79 |
| e769c3f (main) | 7.89 | 1.04 | 1.70 | 5.20 |

M54 recovers about a third of M51's cold regression (+18% → +12%) and
makes exported-type edits faster than before M51; the remaining gap is
the cause recorded above (gbc's own CPU and 160 vs 58 compiler calls).
Later milestones add another +21% cold on the module (6.51 → 7.89 s)
and on some bench programs (textproc 1.18 → 1.81 s), from the larger
runtime and standard library they link; warm and edit builds are
unchanged by them.

### C package tree builds (M51 T13, 2026-12-03)

`bench/buildtime.sh` (8 cores, gcc 11.4, medians of 3; cold: empty
object and lowering cache; warm: nothing changed; body edit: one line
inside a function, `% 1000` to `% 999` in p25/ops.go for the module, a
comment line after the package clause for bench programs, which moves
every line of the file; API edit: a field added to p25's exported
struct). "before" is gbc at 74df17d, just before M51; the module is
generated by `bench/module_gen.py` (50 packages, 150 Go files, Go input).

| program | gbc | cold (s) | warm (s) | body edit (s) | API edit (s) |
|---|---|---|---|---|---|
| 50-package module | before (74df17d) | 5.54 | 4.83 | 5.61 | 5.47 |
| 50-package module | M51 | 6.76 | 1.58 | 2.40 | 6.30 |
| atomiccount | before (74df17d) | 0.87 | 0.12 | 0.12 | - |
| atomiccount | M51 | 0.87 | 0.06 | 0.12 | - |
| binarytrees | before (74df17d) | 0.27 | 0.12 | 0.12 | - |
| binarytrees | M51 | 0.31 | 0.06 | 0.13 | - |
| closures | before (74df17d) | 0.27 | 0.16 | 0.15 | - |
| closures | M51 | 0.32 | 0.06 | 0.16 | - |
| daisy | before (74df17d) | 0.87 | 0.13 | 0.13 | - |
| daisy | M51 | 0.87 | 0.06 | 0.13 | - |
| deferloop | before (74df17d) | 0.31 | 0.13 | 0.13 | - |
| deferloop | M51 | 0.33 | 0.06 | 0.14 | - |
| fanin | before (74df17d) | 0.90 | 0.12 | 0.12 | - |
| fanin | M51 | 0.89 | 0.06 | 0.12 | - |
| fib | before (74df17d) | 0.31 | 0.12 | 0.12 | - |
| fib | M51 | 0.32 | 0.05 | 0.13 | - |
| fileio | before (74df17d) | 1.95 | 0.89 | 0.87 | - |
| fileio | M51 | 2.15 | 0.33 | 0.63 | - |
| generics | before (74df17d) | 0.38 | 0.34 | 0.34 | - |
| generics | M51 | 0.36 | 0.07 | 0.34 | - |
| maps | before (74df17d) | 0.36 | 0.21 | 0.20 | - |
| maps | M51 | 0.35 | 0.06 | 0.16 | - |
| mergesort | before (74df17d) | 0.31 | 0.14 | 0.14 | - |
| mergesort | M51 | 0.34 | 0.06 | 0.14 | - |
| mutexcount | before (74df17d) | 0.91 | 0.12 | 0.12 | - |
| mutexcount | M51 | 0.99 | 0.06 | 0.13 | - |
| parsum | before (74df17d) | 0.96 | 0.15 | 0.15 | - |
| parsum | M51 | 1.00 | 0.06 | 0.16 | - |
| pingpong | before (74df17d) | 0.95 | 0.13 | 0.13 | - |
| pingpong | M51 | 0.96 | 0.06 | 0.13 | - |
| rctree | before (74df17d) | 0.32 | 0.15 | 0.15 | - |
| rctree | M51 | 0.35 | 0.06 | 0.14 | - |
| shapes | before (74df17d) | 0.39 | 0.27 | 0.25 | - |
| shapes | M51 | 0.37 | 0.06 | 0.23 | - |
| sieve | before (74df17d) | 0.30 | 0.11 | 0.10 | - |
| sieve | M51 | 0.32 | 0.05 | 0.10 | - |
| sorting | before (74df17d) | 2.26 | 1.40 | 1.36 | - |
| sorting | M51 | 2.48 | 0.62 | 1.25 | - |
| spawn | before (74df17d) | 0.87 | 0.13 | 0.13 | - |
| spawn | M51 | 0.88 | 0.06 | 0.14 | - |
| strings | before (74df17d) | 0.27 | 0.13 | 0.13 | - |
| strings | M51 | 0.31 | 0.06 | 0.13 | - |
| textproc | before (74df17d) | 1.10 | 0.73 | 0.71 | - |
| textproc | M51 | 1.12 | 0.43 | 0.63 | - |
| tokenize | before (74df17d) | 0.27 | 0.15 | 0.15 | - |
| tokenize | M51 | 0.32 | 0.06 | 0.14 | - |
| workerpool | before (74df17d) | 0.88 | 0.14 | 0.14 | - |
| workerpool | M51 | 0.87 | 0.06 | 0.14 | - |

Warm builds of the bench programs fall to 0.05–0.06 s except where the
front end dominates (fileio 0.33, sorting 0.62, textproc 0.43 s). The
module's cold build is 22% slower and an exported-type edit 15% slower
(docs/design/0041 "Measurements (T13)").

Instances (`bench/instances_gen.py`, 1,000 types used as `Box[Si]`,
`[]Si` and `map[string]Si`: 3,002 instance files, 13 MB of C), cold:

| instance units | build (s) |
|---|---|
| before M51 (static copies per unit) | 33.5 |
| one unit (T6) | 91.5 |
| one per instance | 203.3 |
| batches of 64 | 42.8 |
| batches of 400 | 41.4 |
| batches of 256 KB (T13, kept) | 42.6 |

### Incremental builds (M51 T10, 2026-12-03)

A generated one-file program of 600 functions (13,211 lines, 3.3 MB of
C, `gbc build`, 8 cores, 3 runs each): cold cache 4.9 s; after editing
one function body 1.4 s; unchanged 1.0 s (front end and link). Before
user units were cached, every rebuild compiled all user units (about
4.0 s with the runtime cached). Changing an exported type still
recompiles every user unit (docs/limitations.md, "C package tree").

### Lowering cache (M47 T12, 2026-12-02)

`gbc check` of Go input, cold (empty `lowered/` cache) and warm (the
lowered files reused), x86-64 Linux, wall time of the command:

| input | cold (s) | warm (s) |
|---|---|---|
| testdata/translate/mod/inventory (-clone, 2 packages) | 1.22 | 0.33-0.37 |
| testdata/translate/life.go | 0.23 | 0.08 |
| testdata/translate/server.go | 0.13 | 0.06 |
| testdata/translate/lexer.go | 0.13 | 0.06 |

A hit skips translation, including the translator's own GBC check of
its output; the compilation proper still runs. Debug builds (Go input,
`-g`) now map the temporary build directory away
(`-fdebug-prefix-map`), so cold, warm and cache-off builds are
byte-identical.

### sync.Map (M94 T7, 2026-12-10): not measured

GBC's `sync.Map` (prelude, 0072 decision 5) is a Go map of hash
buckets under one mutex: every operation takes the lock, a store or
delete rebuilds its key's bucket (usually one entry), a load clones an
`arc` handle (an atomic increment, and a decrement when it is dropped),
a miss clones a shared nil handle, and keys converted to `any` allocate.
Go's `sync.Map` reads without a lock; read-mostly maps loaded by many
goroutines will contend here. No benchmark yet.

### Scheduler scaling (M25, 2026-11-16)

Per-worker run queues with work stealing, WaitGroup and timers off the
scheduler lock, per-mutex wait queues (0017 "Implementation"). Best of
3, 8 workers, seconds, on 96af0ea; three best-of-3 sets show the
spread. Go 1.26 with `GOMAXPROCS=8`.

| benchmark | M15 | M25 (three sets) | go | M25 bar |
|---|---|---|---|---|
| spawn | 1.2–1.45 (1.27 today) | 0.507 / 0.496 / 0.598 | 1.005 | ≤ 0.5: not reliably met |
| daisy | 0.31 (0.21 today) | 0.204 / 0.207 / 0.208 | 0.104 | ≤ 0.2: not met |
| pingpong | 0.03 | 0.052 / 0.050 / 0.051 | 0.136 | ≤ Go: met |
| workerpool | 0.14 | 0.136 / 0.134 / 0.135 | 0.083 | ≤ 0.154: met |
| mutexcount | 0.34 | 0.126 / 0.139 / 0.131 | 0.516 | ≤ 0.374: met |
| atomiccount | 0.51 | 0.578 / 0.505 / 0.590 | 0.603 | ≤ 0.561: noise (0.50–0.63 before M25 too) |
| parsum | 0.08 | 0.082 / 0.083 / 0.083 | 0.079 | ≤ 0.088: met |
| fanin (new) | — | 0.507 / 0.482 / 0.480 | 0.314 | — |

At close-out (2026-11-16) these numbers were accepted as M25's result:
spawn beats Go, daisy's remaining cost is stack setup in the kernel
(queued as M31), and atomiccount does not schedule in its loop. Channel
paths still take the scheduler lock (queued as M30).

Worker scaling (ms, best of 3, after T3):

| benchmark | 1 worker | 2 workers | 8 workers |
|---|---|---|---|
| spawn | 237 | 495 | 570 |
| daisy | 197 | 205 | 211 |
| workerpool | 136 | 101 | 135 |
| pingpong | 34 | 52 | 52 |
| mutexcount | 76 | 410 | 114 |

`spawn` on 8 workers fell from 1.27 to ~0.5 s and now beats Go; on one
worker it is slower than at M15 (0.24 vs 0.17 s) and `pingpong` costs
~10 ms more: queue operations are locked instructions where the M15
code used plain stores under the single lock. `daisy` is bound by the
kernel (an `mmap` and an `mprotect` per stack, ~22 000 page faults:
0.11 s system time). `atomiccount` has no scheduling in its loop; its
spread comes from core placement.

### Channel contention (M25 T4, 2026-11-16)

`bench/fanin.go` (new; 16 producers × 100k values into one channel of
capacity 128, one consumer; Go twin `bench/go/fanin.go`, same output).
Best of 3, seconds; `GBC_MAXPROCS` / `GOMAXPROCS` = workers. Lock
counts from a `-DGBC_LOCKSTATS` build (`gbc build -cc` with a wrapper
adding the flag): acquisitions of the scheduler lock (`gbc_sched_mu`,
channels and WaitGroup waiters) and of the run-queue lock (`gbc_qmu`).

| benchmark | workers | gbc | go | sched lock (contended) | run-queue lock (contended) |
|---|---|---|---|---|---|
| fanin | 1 | 0.090 | 0.092 | 3 200 000 (0) | 0 |
| fanin | 2 | 0.364 | 0.278 | 3 200 000 (3 172 917) | 1 (0) |
| fanin | 8 | 0.516 | 0.309 | 3 200 000 (1 999 111) | 214 789 (11 138) |
| workerpool | 1 | 0.136 | 0.158 | 800 002 (0) | 0 |
| workerpool | 2 | 0.100 | 0.093 | 800 005 (171 099) | 1 (0) |
| workerpool | 8 | 0.133 | 0.083 | 800 005 (715 124) | 7 587 (36) |
| pingpong | 1 | 0.033 | 0.094 | 800 001 (0) | 0 |
| pingpong | 2 | 0.052 | 0.113 | 800 002 (0) | 2 896 (0) |
| pingpong | 8 | 0.052 | 0.123 | 800 003 (1) | 2 661 (0) |

Every channel operation takes the scheduler lock once; with more than
one worker it is the most contended lock in channel-heavy programs
(62–99% of acquisitions in `fanin`, 89% in `workerpool` on 8 workers;
the run-queue lock is negligible). `fanin` uses one channel, so a lock
per channel would not reduce its contention (Go's per-channel lock is
just as contended there); `workerpool`'s two channels would split it.
`pingpong` stays on one worker (handoff through `runnext`) and is
uncontended.

### Guard install per chunk (M66 T3, 2026-12-10): KVM guest

On Linux 6.13+ (guard regions) a new 8 MiB chunk's stack guards are
installed with one vectored `process_madvise` per 16 slots, and the
slots' top pages prefaulted with `MADV_POPULATE_WRITE` the same way
(0085 decision 3 (a) and (b)). Guest Linux 6.15.11, 2 vCPUs and 2
workers (CPU budget while four lanes shared the host), `tm.go` 30 runs
per variant, 3 rounds; ratio to Go of the median, per round:

| variant | daisy / Go | vs one `madvise` per stack |
|---|---|---|
| one `madvise` per stack (`GBC_STACKGUARD=madvise`) | 0.99 / 1.16 / 0.84 | |
| vectored guards | 0.92 / 1.00 / 0.80 | −6.3% / −13.8% / −4.5% |
| vectored guards + top-page prefault (kept, the default) | 0.89 / 0.97 / 0.79 | −9.5% / −16.6% / −6.1% |

spawn (vectored vs per stack, 10 runs): +0.1% median; goexit −2.5%.
The host (Linux 6.8, `mprotect`) is unchanged: the probe fails before
the vectored path is tried.

### Goroutine stack reuse (M66 T2, 2026-12-10)

Since M66 an exited goroutine's stack is never unmapped: beyond the warm
caches it goes to a cold list after its memory is released with batched
`madvise(MADV_DONTNEED)` (docs/design/0085-goroutine-stack-reuse.md).
Ratios GBC/Go of the median wall-clock time (`bench/guardvm/tm.go`,
interleaved), 8 workers, `-release`. Guest: `GUEST=bench/guardvm/m66.sh
bench/guardvm/run.sh` (Linux 6.15.11, guard regions, 8 vCPUs), 30 runs
per variant, 3 rounds, median and range of the per-round ratios. Host
(Linux 6.8, `mprotect`): the machine was shared by four build lanes
(load 40-66), so the host numbers compare the T1 and T2 binaries in the
same interleaved run (10-15 runs per variant, one round); absolute
times are 2-4x the quiet machine's.

| benchmark | T1 (before) | T2 | bar |
|---|---|---|---|
| goexit, guest | 9.90 (9.08-10.38) | 2.69 (2.57-3.46) | 1.25: not met |
| goexit, guest, `MADV_FREE` variant | | 2.26 (2.09-2.88) | |
| manyg 100000, guest | 4.91 (4.90-5.04) | 1.32 (1.29-1.56) | 1.25: not met |
| manyg 100000, guest, `MADV_FREE` | | 1.42 (1.36-1.73) | |
| goexit, host | 5.50 | 3.53 (`MADV_FREE` 2.77) | 1.25: not met |
| daisy, guest | 0.74 (0.71-0.76) | 0.75 (0.70-0.76) | within 5% |
| daisy, host | 2.05 | 1.88 | within 3%: no regression |
| spawn / pingpong / workerpool, guest | 0.93 / 0.35 / 1.11 | 0.96 / 0.33 / 1.08 | within 5% (noise) |
| mutexcount / atomiccount / parsum / fanin, guest | 0.57 / 0.95 / 0.93 / 0.66 | 0.57 / 0.94 / 0.95 / 0.55 | within 5% (noise) |

* `strace -f -c` of goexit on the host: T1 86 600 `munmap` (33% of
  system-call time), T2 13 `munmap` (start-up and exit only) and 17 393
  `madvise` releasing 86 500 stacks (5 stacks per call after merging);
  `mprotect` 87 906 → 30 692 (round 1 only: recycled stacks keep their
  guard). goexit max RSS on the host: 145 140 KB → 133 600 KB (median of
  5).
* What remains: on the host goexit's wall time is 3.8 s against 1.2 s of
  CPU time (idle workers woken by `futex` under a load of 40-66, and
  round 1's 30 000 `mprotect` guards); in the guest round 1 (new
  stacks, guard install and first touch) and the page faults of
  recycled cold stacks (their memory was released). `MADV_FREE` gains
  16% on goexit but loses 7% on manyg and leaves RSS at its peak: not
  kept (0085 decision 2).
* 200 000 live goroutines still run in the guest (2 vCPUs); on the host
  30 000 run and 40 000 stop with the `vm.max_map_count` fatal error.

### Stack guard regions (M33, 2026-12-05): measured in a KVM guest

Since M33 the runtime installs each stack's guard with
`madvise(MADV_GUARD_INSTALL)` when a start-up probe finds it (Linux
6.13+), `mprotect` otherwise. The reference machine (i7-4770HQ, 8
threads, Linux 6.8) has no guard regions, so T2 measured in a KVM guest
on it: mainline Linux 6.15.11 (kernel.ubuntu.com build), 8 vCPUs
(`-cpu host`), 6 GiB, QEMU 11.1.1, an initramfs root
(`bench/guardvm/run.sh`). The guest has no `perf`: `bench/guardvm/tm.go`
times 30 interleaved runs per variant (wall clock, one warm-up run).
GBC (`-release`, glibc linked statically, gcc 11) runs the same binary
with `GBC_STACKGUARD=madvise` and `GBC_STACKGUARD=mprotect` (the M31
code path), Go 1.26 (`CGO_ENABLED=0`) alongside; `GBC_MAXPROCS` =
`GOMAXPROCS` = 8. The host was shared (load 5–7), so a run's standard
deviation is 5–20% in the guest (2–3% for the same binaries on the
host); six rounds (two boots × three) give the ranges below.

| benchmark | madvise | mprotect | go | madvise vs mprotect (per round) |
|---|---|---|---|---|
| spawn | 0.45–0.60 | 0.45–0.60 | 0.45–0.64 | −3.3% to +0.6% |
| daisy | 0.13–0.21 | 0.19–0.30 | 0.12–0.21 | −32% to −27% |
| pingpong | 0.046–0.062 | 0.045–0.063 | 0.10–0.17 | −2.0% to +1.1% |
| workerpool | 0.082–0.104 | 0.083–0.102 | 0.100–0.119 | −1.1% to +1.9% |
| mutexcount | 0.139–0.159 | 0.142–0.156 | 0.33–0.41 | −8.6% to +2.1% |
| atomiccount | 0.436–0.455 | 0.428–0.453 | 0.42–0.48 | +0.4% to +4.2% |
| parsum | 0.084–0.115 | 0.087–0.116 | 0.080–0.114 | −4.1% to +3.3% |
| fanin | 0.16–0.19 | 0.16–0.19 | 0.28–0.39 | −0.9% to +1.0% |

* **`daisy` against Go (bar: within 5%): not met in the guest.** Per
  round, madvise vs Go: +9.5%, +8.7%, +6.0%, +10.8%, +16.3%, −2.3%
  (median +9%); with `mprotect` it was +43% to +63%. Guard regions
  remove the guard's mapping split (system time 0.15–0.20 → 0.09–0.13
  s; Go 0.06–0.10 s); what remains is one `madvise` per new stack and
  the first touch of each 256 KiB stack, where Go's 8 KiB stacks need
  neither. Whether a 6.13+ machine without virtualisation meets the 5%
  is still open (page faults and system calls cost more in a guest).
* **The rest of the M25 table:** within 5% of the `mprotect` (M31) path
  in every round except one `mutexcount` round, 8.6% *faster* (its runs
  vary by 12–23%). Absolute times are not comparable with the M31 table
  (a guest on a loaded host); the same static binaries on the host give
  `daisy` 0.208 s (`mprotect`) and Go 0.105 s (30 interleaved runs), as
  in M31 (0.201 / 0.101).
* **Live goroutines** (`bench/guardvm/manyg.go`: n goroutines blocked on
  one channel at once, default `vm.max_map_count` 65 530): with guard
  regions 40 000, 100 000 and 200 000 run; with `mprotect` 30 000 runs
  and 40 000 stops with `fatal error: runtime: cannot allocate a
  goroutine stack (out of memory, or too many memory mappings: see
  vm.max_map_count)` (as on the host). They are slow to end, on both
  paths: 30 000 goroutines take 0.62–0.64 s (madvise) / 0.73–0.82 s
  (mprotect) against Go's 0.15–0.16 s, 100 000 take 2.3–2.4 s against
  0.46–0.53 s (means of 10 interleaved runs, two boots), almost all
  system time. A goroutine that exits beyond the stack caches (64 per
  worker, 1 024 global) `munmap`s its stack; `strace -c` on the host
  (30 000, `mprotect`): 28 720 `munmap` calls, 61% of system-call time.
  Not a guard cost; see docs/limitations.md.

### Goroutine stacks (M31, 2026-11-17, a3c3661)

Stacks carved from worker-local 8 MiB chunks (one `mmap` per chunk, an
`mprotect` per guard; 0017 "Stacks"). The M25 table refreshed: 8
workers, `-release`, `perf stat` means in seconds (GBC before/after: 3
interleaved rounds of `-r 30`, the range shown; after and Go: one more
`-r 20` run). Go 1.26 with `GOMAXPROCS=8`.

| benchmark | before (2dba622) | after | after, `-r 20` | go |
|---|---|---|---|---|
| spawn | 0.555–0.585 | 0.546–0.570 | 0.539 | 0.915 |
| daisy | 0.214–0.218 | 0.197–0.202 | 0.201 | 0.101 |
| pingpong | 0.052 | 0.040–0.042 | 0.042 | 0.148 |
| workerpool | 0.071 | 0.071 | 0.071 | 0.088 |
| mutexcount | 0.161–0.180 | 0.140–0.169 | 0.156 | 0.547 |
| atomiccount | 0.557–0.593 | 0.573–0.587 | 0.579 | 0.596 |
| parsum | 0.082 | 0.083 | 0.083 | 0.080 |
| fanin | 0.173–0.175 | 0.172–0.174 | 0.175 | 0.328 |

`daisy` best of 3 (three sets): 0.21/0.21/0.21 → 0.18/0.19/0.19 s (bar
≤ 0.21). On one worker `strace -c` counts 676 `mmap` (was 20 009) and
20 005 `mprotect`; without the guards `daisy` would take 0.106 s (M31
T1), so the guard `mprotect` (a mapping split, ~7 µs) is the remaining
gap to Go. `pingpong` got faster without touching its path (two fields
added to the worker structure move its later fields); treat it as
layout, not as a stack effect.

### Channel locks (M30, 2026-11-16, efadf2a)

A lock per channel; `select` locks its channels in address order; the
channel lock word is padded to its own cache lines and its contended path
spins with exponential backoff (0017 "Channel locks", "Contended channel
locks"). The one-file build (`gbc emit-c` + `gcc -O2`; `-release` came
with M26 T5) is used for GBC before (c8e7bab,
"M25") and after. Best of 3, milliseconds, GBC / Go 1.26
(`GBC_MAXPROCS` = `GOMAXPROCS` = workers).

| benchmark | 1 worker | 2 workers | 8 workers | 8 workers, M25 build | bar |
|---|---|---|---|---|---|
| fanin | 111 / 92 | 130 / 272 | 219 / 226 | 489–513 | ≤ 400: met |
| workerpool | 136 / 156 | 83 / 92 | 72 / 87 | 132–136 | ≤ 108: met |
| pingpong | 32 / 93 | 56 / 99 | 58 / 118 | 53–56 | |
| spawn | 247 / 411 | 509 / 394 | 496 / 795 | 482–613 | |
| daisy | 201 / 114 | 219 / 97 | 225 / 99 | 213–233 | |
| mutexcount | 64 / 58 | 365 / 300 | 246 / 427 | 125–242 | |
| atomiccount | 117 | 430 | 502 | 494–583 | |
| parsum | 190 | 126 | 78 | 79–82 | |

Against the M25 build, interleaved runs (medians of 6–20 best-of-3
sets): on 8 workers `spawn` −2%, `daisy` +2%, `pingpong` ±1%, `parsum`
and `atomiccount` unchanged; on 1 worker every benchmark is within +3%
(`fanin` 108 → 111); on 2 workers `fanin` 376 → 130 and `workerpool`
98 → 82. `mutexcount` takes no channel lock; its medians against the M25
build came out +26%, +3%, +17% and −2% in four comparisons. Recorded
first as noise, it was a real 10–20% regression, found with `perf stat
-r 30` in M31: the deadlock-count fix 1bd055f put a counter written at
every park on `gbc_tnext`'s cache line. Fixed in 7507489 (the counter
has its own cache lines): `mutexcount` 0.203–0.226 s against the M25
build's 0.208–0.223 s.

Lock acquisitions (`-DGBC_LOCKSTATS`; contended in parentheses). The
scheduler lock is no longer taken on these paths (M25: once per channel
operation, `fanin` 3.2M with 2.0M contended on 8 workers):

| benchmark | workers | channel locks | run-queue lock |
|---|---|---|---|
| fanin | 2 | 3 200 000 (31 356) | 1 (0) |
| fanin | 8 | 3 200 000 (464 071) | 118 879 (2 578) |
| workerpool | 2 | 800 005 (5 818) | 1 (0) |
| workerpool | 8 | 800 005 (185 198) | 267 (4) |
| pingpong | 8 | 800 003 (0) | 2 505 (0) |

At close-out (2026-11-17, 7306450, `perf stat -r 30`, 8 workers, mean
± error, M25 build → HEAD): fanin 0.493 → 0.222 s, workerpool 0.135 →
0.073 s, mutexcount 0.211 → 0.195 s, daisy 0.234 → 0.227 s, spawn
0.543 → 0.576 s (±3%; medians 588 → 566 ms), atomiccount 0.574 → 0.571
s, parsum 0.082 → 0.083 s, **pingpong 55.5 → 62.7 ms**. pingpong was
level at T3 (efadf2a: 56.7 ms); the maintenance fix 7507489, which
padded the goroutine counter, moved the runtime's other hot globals
onto different cache lines and cost it 12% on 8 workers (1 worker
level). A layout fix for those globals follows (maintenance).

What mattered on `fanin` (8 workers): per-channel locks alone made it
slower (1.67 s) until the lock word moved off the data's cache lines
(0.50 s); the spin count (25 to 6400 pauses) did not matter; exponential
backoff between attempts did (0.22 s).

### Generic sort (M29 T3, 2026-11-17)

`sort` written in GBC (`stdlib/_src/sort`) against the built-ins, as in
T2 (`bench/sorting.go` phases, best of 3 `perf stat` means, seconds;
`search` and `aresorted` repeated in a scratch copy so generating the
data is negligible).

| benchmark / phase | functions | built-in | library | change |
|---|---|---|---|---|
| sorting `sortints` | `Ints`, `Float64s`, `Strings` | 0.214 | 0.194 | −9.5% |
| sorting `slice` | `Slice` (300k structs) | 0.088 | 0.069 | −22% |
| sorting `slicestable` | `SliceStable` (200k) | 0.057 | 0.099 | **+74%** |
| sorting `search` ×3 | `SearchInts`, `SearchStrings`, `SearchFloat64s` | 2.151 | 2.231 | +3.7% |
| sorting `aresorted` ×10 | `IntsAreSorted`, `SliceIsSorted` | 1.454 | 1.489 | +2.4% |
| textproc | `Slice`, `slices.Sort` | 0.168 | 0.171 | +1.6% |
| generics | (none) | 0.660 | 0.655 | −0.8% |

`SliceStable` keeps its built-in (same cause as `slices.SortStableFunc`).
`sort.Sort` and `sort.Stable` are new (no built-in): the `iface` phase
(`Sort` on 300k structs, `Stable` on 100k, through `sort.Interface`)
takes 0.117 s.

### Generic slices (M29 T2, 2026-11-17)

The `slices` functions written in GBC (`stdlib/_src/slices`) against the
compiler built-ins they replace (0030 decision 5: within 10%, `-release`,
best of 3 `perf stat` means, seconds). `bench/sorting.go` runs one phase
per argument; the scan-type phases repeated 10× (scratch copy) so that
generating the data is negligible.

| benchmark / phase | functions | built-in | library | change |
|---|---|---|---|---|
| sorting `sort` | `Sort` (ints, 4 × 300k) | 0.108 | 0.095 | −12% |
| sorting `sortstr` | `Sort` (strings, 200k) | 0.094 | 0.083 | −12% |
| sorting `sortfunc` | `SortFunc` (300k structs) | 0.082 | 0.064 | −22% |
| sorting `stable` | `SortStableFunc` (200k) | 0.054 | 0.092 | **+73%** |
| sorting `issorted` ×10 | `IsSorted`, `IsSortedFunc` | 1.311 | 1.314 | +0.3% |
| sorting `scan` ×10 | `IndexFunc` + `ContainsFunc` | 1.407 | 1.634 | **+16%** |
| sorting `equal` ×10 | `Equal` (ints, strings) | 0.795 | 0.810 | +1.9% |
| sorting `reverse` ×10 | `Reverse` (ints, strings) | 0.328 | 0.336 | +2.6% |
| textproc | `Sort` | 0.182 | 0.168 | −7.3% |
| generics | (none) | 0.659 | 0.661 | +0.3% |

Kept as built-ins: `SortStableFunc` (Go's in-place insertion sort and
symMerge, O(n log² n), against the built-in's merge sort with a buffer;
both are stable, so results are the same) and `IndexFunc`/`ContainsFunc`
(each alone is within 2%: 0.758 vs 0.744 s and 0.743 vs 0.744 s; used
together in one function, gcc stops inlining `IndexFunc`, so the
predicate is called indirectly through its closure trampoline).

### Unity release builds (M51 T11, 2026-12-03)

`-release` now compiles `release.c`, which includes the C tree's units,
with `-fwhole-program` (docs/design/0041 "Release builds (T11)"). Against
the previous one-file program, same flags, 23 `bench/` programs, median
of 5 alternating runs: run time ratios 0.94–1.06, all within noise (the
extremes are concurrent programs with identical machine code). `.text`
shrinks where unused code was kept: sorting 184,753 → 104,418 bytes,
fileio 146,568 → 71,724, generics 17,448 → 14,152, shapes 15,297 →
14,422; the others are within 20 bytes. Compile: sorting 4.65 s (cc
alone) → 3.53 s (all of `gbc build -release`), textproc 1.48 → 1.77 s,
fib 0.16 → 0.18 s.

### Release builds (M26 T5, 2026-11-17)

`gbc build -release` compiles the whole program as one C file
(docs/design/0027-build-cache.md decision 5). Against the one-file build of
T1 (`T1`, main@46036a3), `perf stat -r 15` means, this machine (8 CPUs,
default `GBC_MAXPROCS`). The one-file C declares every runtime and
generated function `static` and drops the `inline` the unit build needs on
ten runtime fast paths (`@unit-inline`); `gbc_mutex_lock`/`unlock` are
`noinline` (inlined into mutexcount's loop they cost 21%).

```
bench             T1 (s)  release    dt%    sizeT1  release     ds%
atomiccount       0.583    0.583    0%*     45640    37552  -17.7%
binarytrees       1.998    1.997   -0.0%    30200    30200   +0.0%
closures          0.275    0.278   +1.3%    30576    22176  -27.5%
daisy             0.220    0.218   -0.8%    50224    42096  -16.2%
deferloop         0.130    0.130   +0.2%    30192    21800  -27.8%
fanin             0.527    0.179  -66.0%    54200    46128  -14.9%
fib               0.030    0.031   +4.1%    25408    17016  -33.0%
fileio            0.526    0.525   -0.2%    86504    90992   +5.2%
generics          0.628    0.635   +1.1%    39432    47816  +21.3%
maps              0.432    0.425   -1.5%    34744    22216  -36.1%
mergesort         0.482    0.482   +0.2%    30328    21840  -28.0%
mutexcount        0.167    0.177   +6%*     45808    37672  -17.8%
parsum            0.082    0.083   +0.1%    54616    46544  -14.8%
pingpong          0.051    0.052   +1%*     50336    42208  -16.1%
rctree            0.277    0.277   +0.0%    30288    21848  -27.9%
shapes            0.102    0.100   -2.1%    44424    44712   +0.6%
sieve             0.110    0.111   +0.7%    25976    17488  -32.7%
spawn             0.643    0.646   +0%*     45912    37768  -17.7%
strings           0.113    0.076  -32.9%    30328    21888  -27.8%
textproc          0.184    0.182   -1.4%    71456    75896   +6.2%
tokenize          0.344    0.346   +0.6%    30480    22040  -27.7%
workerpool        0.135    0.071  -47.5%    50464    42336  -16.1%
```

`*`: medians of 6–10 interleaved rounds of `perf stat -r 20` (single runs of
these vary by 15–25%). mutexcount's +6% is within its spread
(0.169–0.198 s vs 0.159–0.201 s); a hand build with the same lock code
measured −1%. generics' code (`size` text) grows 4% (29373 → 30567 bytes);
the file grows 21% because `.text` crosses a 4 KB page. fanin, workerpool
and strings are faster from M30 and later runtime changes, not from the
build mode.

### Unit builds (M26 T2, 2026-11-16, d4efb55)

Default builds compile one C unit per package plus the runtime
(docs/design/0027-build-cache.md); run time and size against the one-file
build (`A`, main@46036a3), best of 5, this machine (8 CPUs). `-release`
(M26 T5) restores the one-file build.

```
bench               A        B     dt%    sizeA    sizeB     ds%
atomiccount     0.572    0.587   +2.6%    45640    38000  -16.7%
binarytrees     2.006    1.979   -1.4%    30200    34808  +15.3%
closures        0.275    0.273   -0.5%    30576    22456  -26.6%
daisy           0.213    0.224   +5.0%    50224    42752  -14.9%
deferloop       0.130    0.143   +9.7%    30192    30464   +0.9%
fanin           0.498    0.472   -5.4%    54200    42632  -21.3%
fib             0.030    0.031   +2.0%    25408    21664  -14.7%
fileio          0.587    0.609   +3.8%    86504   101072  +16.8%
generics        0.646    0.651   +0.7%    39432    47872  +21.4%
maps            0.413    0.414   +0.2%    34744    26776  -22.9%
mergesort       0.482    0.482   -0.1%    30328    22184  -26.9%
mutexcount      0.138    0.103  -25.5%    45808    38200  -16.6%
parsum          0.083    0.083   +0.1%    54616    42928  -21.4%
pingpong        0.051    0.056  +10.4%    50336    42752  -15.1%
rctree          0.278    0.270   -2.8%    30288    22200  -26.7%
shapes          0.103    0.099   -3.4%    44424    49192  +10.7%
sieve           0.111    0.111   +0.1%    25976    17616  -32.2%
spawn           0.485    0.491   +1.3%    45912    38256  -16.7%
strings         0.115    0.089  -22.1%    30328    34576  +14.0%
textproc        0.183    0.201  +10.0%    71456    81656  +14.3%
tokenize        0.345    0.350   +1.3%    30480    22328  -26.7%
workerpool      0.135    0.136   +0.9%    50464    42976  -14.8%
```

## Go-source lowering with the summary cache (M49 T6, 2026-12-04)

Lowering a synthetic 20-package chain module, measured in process:
`translate.Translate` against `translate.BottomUp` with an in-memory
cache. Each package p<i> imports p<i-1> and has one struct, two methods
and an exported function; main calls p19. go1.26.2, this machine
(8 CPUs), single runs, on top of 32bff9a.

| step | packages analysed | time |
|---|---|---|
| whole-program translation | all 21 | 107 ms |
| cold (whole program, seeds the cache) | 21 | 92 ms |
| warm, nothing changed | 0 | 35 ms |
| body edit in p0 (leaf), summary unchanged | 1 | 35 ms |
| body edit in p19, summary unchanged | 1 | 85 ms |
| API change in p0 (a parameter becomes mutview) | 2 (p0, p1) | 48 ms |

A package analysed alone still type-checks and lowers its imports
(T3), so its cost grows with its import closure: p19 alone costs about
as much as the whole program. A fully package-by-package cold run
(no cache, or `BottomUp` without one) costs 761 ms here, 7× the whole
program. That is why a cold build analyses the whole program once and
seeds the cache. Analysing a package without lowering its imports
again, and parallel analysis (T8), are what the scale benchmark (T9)
measures.


## Go-source lowering at scale (M49 T9, 2026-12-04)

`make scale` (`TestScale`, internal/gosrc/scale_test.go) generates a
module of 20 layers × 10 packages plus main (201 packages); each package
imports two packages of the layer below. It times `gbc check` with a
fresh summary cache directory, then edits and re-checks, and finally
checks that the compiled program prints what `go run` prints. go1.26.2,
this machine (8 CPUs), single runs, on top of fa81c2b. `gbc check`
times include process start and type checking, not C compilation.

| step | packages analysed | seconds |
|---|---|---|
| whole-program translation (no cache) | 201 | 1.16 |
| cold, summary cache empty | 201 | 1.64 |
| warm, nothing changed | 0 | 0.41 |
| body edit at the bottom (l00/p3) | 1 | 0.42 |
| body edit at the top (l19/p3) | 1 | 0.96 |
| API change at the bottom (l00/p5) | 3 | 0.43 |
| package by package, no cache, 1 job | 201 | 36.07 |
| package by package, no cache, 8 jobs | 201 | 12.56 |

An edit re-analyses only the edited package, plus the importers whose
inputs changed when its summary changes; a warm check costs about a
third of a whole-program translation. A package analysed alone still
lowers its import closure, so the top layer costs most and the
package-by-package run is about 30× the whole program (2.9× faster with
8 jobs). That is why a cold build seeds the cache from one
whole-program analysis (T6).

## database/sql over fakedb (M80 T7, 2026-12-10)

`bench/sql/main.go` (Go source over Go's test driver `fakedb`, built by
`gbc build` and `go build`, informational): 20 000 prepared INSERTs,
20 000 prepared `QueryRow(...).Scan` of one row of 100, and 2 000
queries of 100 rows scanned into two variables. Two runs each on a
shared machine under load (load average 20-40 on 8 cores, x86-64
Linux, go1.26.2; M80 T6's code):

| | insert (/s) | QueryRow+Scan (/s) | 100-row query (/s) |
|---|---|---|---|
| gbc | 191 000, 190 000 | 13 200, 12 700 | 4 700, 4 300 |
| go | 401 000, 241 000 | 10 000, 10 700 | 7 000, 5 000 |

Inserts are about half Go's rate: each `Exec` converts its arguments
from a borrow on every attempt (0076 decision 5) and fakedb copies
the stored values where Go shares them. `QueryRow` is faster (no GC;
the Rows' state is freed at once), the 100-row query slower (each
`Scan` copies the column values, and `Next`, `Scan` and `Close` take
the Rows' mutex exclusively, 0076 decision 3). The machine's load
moves the numbers by up to 1.7x between runs.

## HTTP requests per second (M34 T5, 2026-12-05)

`bench/http/httphello.go` (Go source, built by `gbc build` and `go
build`): one program serves a hello handler on loopback and runs 4
clients, each sending 20 000 GET requests on one keep-alive connection
(80 000 requests). Three alternating runs each on a shared, loaded
machine (x86-64 Linux, go1.26.2; commit 8317bf8 plus T5):

| | run 1 (s) | run 2 (s) | run 3 (s) | max RSS (KB) |
|---|---|---|---|---|
| gbc | 1.12 | 1.31 | 2.02 | 1920-2048 |
| go | 1.99 | 2.64 | 3.05 | 14080-15072 |

About 60 000 requests/s for GBC against 30 000 for Go at the median.
GBC's server has no network poller (0050 decision 3): each connection's
goroutine blocks in `read` holding a thread, which suits a few busy
connections (no poller round trip, no per-request allocation of a
buffered reader and writer); with thousands of idle connections it
would hold thousands of threads, where Go's netpoller holds none. The
runs vary by up to 2x with the machine's load; the ratio held in all
three.

### File serving (M99 T6)

`http.FileServer`, `ServeFile` and `ServeContent` read the bytes they
send into the buffered response (0050 decision 7), so serving a file
costs its size in memory (once, plus the connection's write) for the
duration of the request, and a multi-range response's multipart body is
built whole before it is written; Go streams the file through a 32 KiB
buffer. Serving many large files at once needs memory for all of them.

### os roots and processes, M99 close-out (T13-T15)

`os.Root` resolves a name one component at a time with `openat` and
`O_NOFOLLOW` (as Go's root_openat.go): a name of n components costs n
system calls plus the operation, and every handle's call locks the
root's shared state once. `Process.Wait` waits with `waitid(WNOWAIT)`
outside the lock and reaps under it (one extra system call per wait).
The default `slog` logger (M99 T12) writes through `log`'s standard
logger: one more mutex per record than a handler of its own. The
out-of-scope members of T15 are rejected when the program is checked
and cost nothing at run time. Not benchmarked; no other M99 change
moves a measured number.

## image codecs and draw (M82 T7, 2026-12-11)

Program: bench/image/image.go, a generated 1024x768 RGBA picture
(a gradient with noise) encoded by `png.Encode` and `jpeg.Encode`
(quality 75) and decoded back, five times each, and composited by
`draw.Draw` 20 times each (RGBA `Src`, a translucent RGBA `Over`, and
the decoded 4:2:0 `YCbCr` `Src` onto RGBA); `gbc build -release`
against `go build`, go1.26.2, three runs each, alternating (load
average 5-11 from another job). Mpixel/s, higher is better:

| | GBC | Go |
|---|---|---|
| png encode | 5.2-5.3 | 4.8-5.1 |
| png decode | 12.1-12.7 | 22.0-24.5 |
| jpeg encode | 22.1-23.7 | 20.9-22.2 |
| jpeg decode | 20.5-21.6 | 28.8-32.1 |
| draw RGBA Src | 2088-2974 | 2070-2566 |
| draw RGBA Over | 129-144 | 106-114 |
| draw YCbCr Src | 134-150 | 142-147 |

Encoded sizes and checksums, and the decoded and drawn pixels' CRCs,
are equal in every run. Encoding and drawing match or beat Go's (the
same code, from Go's source). PNG decoding runs at about 0.53x Go's
(not profiled; inflating is the known slow path, see compress/flate
below) and JPEG decoding at about 0.67x (not profiled; the decoder
reads its bit buffer through a separate byte buffer and copies each
progressive block, docs/design/0081-image.md T6).

## compress/flate and gzip (M71 T8, 2026-12-06)

Program: bench/compress/compress.go, an 8 MiB generated text corpus
compressed by `flate.NewWriter` at levels 1, 6 and 9 (32 KiB writes)
and decompressed by `flate.NewReader` from a `bytes.Reader` (32 KiB
reads), then a `gzip` round trip at the default level; `gbc build
-release` against `go build`, go1.26.2, three runs each (load average
4-8). MB/s of uncompressed data:

| | GBC | Go |
|---|---|---|
| level 1 compress | 116-117 | 127-129 |
| level 6 compress | 12.7-13.0 | 13.1-13.2 |
| level 9 compress | 6.4-6.6 | 6.5-6.7 |
| level 1 decompress | 49-50 | 160-186 |
| level 6 decompress | 74-75 | 303-309 |
| level 9 decompress | 76 | 307-309 |
| gzip round trip | 10.8-10.9 | 12.6-12.7 |

Compressed sizes and checksums are equal in every run. Compression is
within 10% of Go's (the same matcher and Huffman code, from Go's
source). Decompression is about 4x slower: a `bytes.Reader` is an
`io.ByteReader`, so the decompressor reads its input one byte at a
time through the interface (T1 decision: Go does too, but its calls are
devirtualized and inlined), and each `Read` locks the reader's state
(0014: readers keep state behind a mutex so `Read` is shared). The
same stream behind a type with only a `Read` method, which the
decompressor buffers in 4 KiB as Go's `bufio`, decompresses at 78
(level 1) and 125 MB/s (levels 6, 9) under GBC, Go at 182 and 297:
about 2.4x slower (the rest is not profiled yet).

## Start-up cost of package tables (M70 T10, 2026-12-06, 30253ba)

Go builds `html`'s entity maps, the CRC tables and `mime`'s type tables
lazily (`sync.Once`); GBC builds the `Once`-guarded ones before `main`
(0055), so a program pays for them whether or not it calls the
function. Measured with a one-line program per package (`gbc build
-release`, go1.26.2 `go build`), 400 interleaved runs each, median
wall time including process creation (x86-64 Linux, 8 CPUs, a shared
machine at load ~15, so absolute numbers are noisy; the deltas against
`hello` are what matter):

| program | GBC | Go |
|---|---|---|
| `hello` (`fmt.Println`) | 0.62 ms | 1.35 ms |
| `html.UnescapeString` (2 231-entry entity maps) | 0.78 ms (+0.16) | 1.47 ms (+0.12) |
| `crc32.ChecksumIEEE`, `crc64.MakeTable(ISO)` | 0.64 ms (+0.02) | 1.40 ms (+0.05) |
| `mime.TypeByExtension` (reads the system `mime.types` files) | 3.28 ms (+2.7) | 3.12 ms (+1.8) |

The entity maps cost GBC about 0.16 ms at start-up for every program
importing `html`; the CRC tables are negligible. `mime`'s tables are
built on the first call in both (`initMime` under the package lock in
GBC), dominated by reading and parsing the system files. Compiling a
program that imports `html` takes about 13 s (cached library, debug
build) because the entity table is one large initializer; `mime` about
4 s.

## Public-key operations (M76 T7, 2026-12-10)

Program: bench/pubkey/pubkey.go, 200 operations each: Ed25519 sign
and verify of a 128-byte message, X25519 and P-256 private keys from
bytes (`NewPrivateKey`, which computes the public key) and `ECDH`,
ML-KEM-768 decapsulation keys from a seed, encapsulation and
decapsulation. `gbc build -release` against `go build` (Go 1.26.2,
assembly for P-256 and the field arithmetic) and `go build -tags
purego` (the code GBC lowers); best of 3 runs, x86-64 Linux, on a
machine with a load average of about 45 (four lanes building), so the
numbers are informational only. The Ed25519/ECDH checksums printed
are equal in all three builds. µs/op:

| | GBC | Go purego | Go | GBC / purego |
|---|---|---|---|---|
| Ed25519 sign | 811 | 256 | 136 | 3.2× |
| Ed25519 verify | 2 360 | 937 | 281 | 2.5× |
| X25519 key from bytes | 2 476 | 633 | 186 | 3.9× |
| X25519 ECDH | 2 059 | 476 | 245 | 4.3× |
| P-256 key from bytes | 1 277 | 280 | 97 | 4.6× |
| P-256 ECDH | 2 712 | 1 589 | 495 | 1.7× |
| ML-KEM-768 key from seed | 246 | 231 | 421 | 1.1× |
| ML-KEM-768 encapsulate | 153 | 228 | 442 | 0.7× |
| ML-KEM-768 decapsulate | 240 | 408 | 659 | 0.6× |

Under this load the runs vary by 2-3× (GBC's P-256 ECDH: 2 712 to
5 479), so only the order of magnitude is meaningful: the curve
operations take 2-5× Go's pure-Go code (T3's measurement of the NIST
scalar multiplications on a quieter machine: 3.4-7.6×; the same likely
costs, boxed field-element temporaries and copies of aliased
operands), ML-KEM is on par with Go. Not profiled.

## NIST curve scalar multiplication (M76 T3, 2026-12-10)

`crypto/internal/fips140/nistec`, one fixed scalar per curve, best of
3 runs of 200 operations, gbc -O2 against `go build -tags purego` of
the same probe over GOROOT's sources (Go 1.26.2; Go's assembly P-256
on amd64 is faster still), x86-64 Linux, a machine shared with three
other builds (load about 20), so the ratios are rough:

| µs/op            | GBC    | Go    | ratio |
|------------------|--------|-------|-------|
| P-224 ScalarBaseMult | 719 | 209  | 3.4×  |
| P-224 ScalarMult | 2 914  | 515   | 5.7×  |
| P-256 ScalarBaseMult | 441 | 87   | 5.1×  |
| P-256 ScalarMult | 4 196  | 552   | 7.6×  |
| P-384 ScalarBaseMult | 2 594 | 490 | 5.3×  |
| P-384 ScalarMult | 11 907 | 2 577 | 4.6×  |
| P-521 ScalarBaseMult | 7 987 | 1 725 | 4.6× |
| P-521 ScalarMult | 37 152 | 5 471 | 6.8×  |

Not profiled. Likely costs: every `new(fiat.PNNNElement)` temporary of
the point formulas is a heap box (Go's escape analysis keeps them on
the stack), and calls whose operands alias (`p.Add(p, q)`, the table
builds) copy a point, cloning its boxed coordinates. The first
`ScalarBaseMult` per curve also builds its generator table (P-256:
decodes the 43 embedded tables).

## Edwards25519 base-point tables (M76 T1, 2026-12-10)

`crypto/internal/fips140/edwards25519` has two base-point tables (32
affine lookup tables of 8 points, and a 64-point NAF table: about 320
point conversions with a field inversion each). Computed in their
initializers (0077 decision 4's fallback), they cost every program
importing the package about 18 ms at start-up: best of 200 runs of a
program that links the package but never calls it, 19.2 ms against
0.8 ms for an empty program (gbc -O2, x86-64 Linux, a machine shared
with three other builds). They are therefore built on first use, as
Go does, in `once[T]` cells (basepoint_gbc.go): the same program then
starts in 0.98 ms against 0.61 ms (the other package initializers),
and the first `ScalarBaseMult` or `VarTimeDoubleScalarBaseMult` pays
for the build.

## math/big (M73 T6, 2026-12-06)

Program: 20 `Mul`s of two 100,000-bit `Int`s, 5 `String`s of one
(31,269 digits), 20 2048-bit modular `Exp`s, 20 `Float.Sqrt(2)` at
20,000 bits, and 200,000 `a.Add(a, one)` of a 13,873-bit `Int` (the
receiver is an argument: 0070 decision 1 copies it each call) against
200,000 `Add`s of distinct `Int`s. `gbc build -release` against `go
build` (assembly `arith_amd64.s`) and `go build -tags math_big_pure_go`
(Go's pure-Go code, what GBC lowers), go1.26.2, two runs each on a
loaded machine (load average 15-35), so only ratios are meaningful. ms:

| | GBC | Go | Go `math_big_pure_go` |
|---|---|---|---|
| Mul 100k bits x 20 | 82-95 | 29-33 | 35-43 |
| String 31k digits x 5 | 39-59 | 10-20 | 12-25 |
| Exp 2048 bits x 20 | 752-894 | 215-268 | 316-329 |
| Float Sqrt 20k bits x 20 | 29-43 | 20-21 | 19-22 |
| `a.Add(a, one)` x 200k | 54-103 | 4 | 5-6 |
| `d.Add(c, one)` x 200k | 29-40 | 9-15 | 16-20 |

GBC runs Go's pure-Go code 1.5-3x slower than Go's own pure-Go build:
likely causes (not profiled) are the allocating stack (no reuse of
scratch nats, 0070), bounds checks in the word loops and the copies
the GBC (M73) edits add. The aliasing copy of decision 1 (`gbcAliasN := clone(*a)`, one
allocation and a copy of the 217 words per call) makes `a.Add(a, one)`
1.5-2.5x slower than an `Add` into another `Int`; Go's in-place add
is 10-20x faster still. Same outputs in every run.

## crypto hashes and ciphers (M72 T6, 2026-12-05)

Program: SHA-256 and SHA-512 over 4 x 16 MiB through `New`/`Write`/`Sum`,
AES-128-CTR `XORKeyStream` and AES-128-GCM `Seal` of 4 x 16 MiB; `gbc
build -release` against `go build` (assembly: AES-NI, SHA-NI/AVX2,
PCLMULQDQ) and `go build -tags purego` (Go's portable code, what GBC
lowers), go1.26.2, three runs each on a loaded machine (load average
10-25), so only the order of magnitude is meaningful. MB/s:

| | GBC | Go | Go `purego` |
|---|---|---|---|
| SHA-256 | 109-135 | 152-262 | 68-80 |
| SHA-512 | 190-216 | 325-390 | 86-123 |
| AES-128-CTR | 100-125 | 1883-2279 | 64-104 |
| AES-128-GCM | 42-70 | 895-1243 | 32-54 |

GBC compiles Go's generic code (0062 decision 7): it is on par with or
faster than Go's portable build, and 15-30x slower than Go's AES-NI path.
GCM uses the generic table GHASH for every cipher (Go's AES-specific GCM
is not ported, 0062). Same outputs in every run.

## crypto/sha256 (M41 T5, 2026-12-05)

`crypto/sha256` is Go's generic block function lowered from Go source.
Program: four `New`/`Write`/`Sum` passes over 64 MiB, then a million
`Sum256` calls on 64-byte slices; `gbc build -release` against
`go build`, go1.26.2, three runs each on a loaded machine (load average
about 30), so only the order of magnitude is meaningful.

| | GBC | Go |
|---|---|---|
| streaming throughput | 48-51 MB/s | 58-182 MB/s |
| `Sum256` of 64 bytes | 1.3-1.6 µs | 0.9-2.3 µs |

Go uses SHA-NI/AVX2 assembly on amd64; GBC compiles the portable code
(the digest also takes its mutex once per `Write`). Same digests.

## regexp (M41 T4, 2026-12-05)

`regexp` is Go's package lowered from Go source (one-pass, backtracker
and NFA). Program: 20,000 `MustCompile` of an email pattern, a million
`MatchString` on a 30-byte string (backtracker), three million
`FindStringSubmatch` of `^(\d+)-(\d+)$` (one-pass), `FindAllString`
of `[a-z]+ing` and `ReplaceAllString` with a `$` template over 1 MB
(NFA, about 28,000 matches), and an NFA search of 1.2 MB with no
match; `gbc build -release` against `go build`, go1.26.2, two runs
each on a loaded machine (load average 22-48): only ratios are
meaningful.

| | GBC | Go |
|---|---|---|
| `MustCompile` | 62-122 µs | 45-50 µs |
| `MatchString`, short (backtrack) | 4.7-5.5 µs | 3.0-3.1 µs |
| `FindStringSubmatch` (one-pass) | 1.9-2.0 µs | 1.4-2.7 µs |
| `FindAllString`, 1 MB | 366-478 ms | 171-272 ms |
| `ReplaceAllString`, 1 MB | 605-639 ms | 252-332 ms |
| NFA search, 1.2 MB | 0.3-3.6 ms | 0.3-1.8 ms |

GBC is 1-2.5x Go's time: matcher state is allocated for each search
(Go reuses it from a `sync.Pool`), the syntax tree is copied where Go
shares it (`Simplify`, compile), and each match result is an owned
slice. The matchers never slice the text (GBC string slicing copies;
an early version that did was quadratic).

## Reflection data in descriptors (M42 T2, 2026-12-05)

`docs/design/0038-type-descriptors.md` amendment A5: descriptors carry
reflection data only in programs that link `reflect`. Measured with
`size` on the 23 benchmark programs (`bench/*.go`), built by the
compiler before M42 (b93eaa8) and after T2: `text` is identical for
all 23; `data` is identical for 19 of them and grows by
the descriptors' new `rt` pointer (8 bytes each, `NULL`) where they
have dynamic types: fileio +232, textproc +104, sorting +72, shapes +40
bytes. A program that links `reflect` pays for the data:
`testdata/run/reflect_read.go` (13-field structs, maps, slices) is 163
KB of text and 8.9 KB of data.

M64 T1 (0057): each reflection descriptor gains four pointers (`vt`,
`mdel`, `clone`, `ovt`; the clone thunk and owned table only when the
program calls `MutValue.SetFrom`), and map types a delete thunk.
Measured with `size` against main before M64 (5bac075):
`testdata/run/reflect_read.go` 169.8 KB text / 9.4 KB data before,
172.2 KB / 10.4 KB after (the descriptors now also reference each
type's `any` method table, so more of those tables are emitted);
`bench/shapes.go`, which does not link `reflect`, is unchanged but for
20 bytes of `#line` numbers (the runtime header grew).
`testdata/run/reflect_setters.go` (the translated setter decoder) is
182.3 KB text / 8.6 KB data.

M42 T6: `log/slog` imports `encoding/json` (its JSON handler writes
values of other types with `json.Marshal`), so every program using slog
links json and reflect. A text-handler hello world (`slog.New(
slog.NewTextHandler(os.Stdout, nil)).Info("hi", "n", 1)`), measured
with `size`: 246 KB text / 4.2 KB data before, 424 KB / 12.7 KB after
(the file, with debug info, 2.8 MB to 5.8 MB). Not avoided: the JSON
form is computed when the attribute is made, before the handler is
known, so a value of another type is also marshalled (once) when only a
text handler logs it.

M99 T12: every enabled record made by a logging call gbc translate saw
(its `...At` form) registers its call site in runtime's call-site table
(`runtime.CallerSite`, 0072 decision 11): a global lock and a linear
scan of the sites registered so far (an integer compare per site before
any string compare), for Go's `runtime.Callers`. Disabled levels skip
it. `HandlerOptions.ReplaceAttr` is called through an `arc` (one
indirection); a ReplaceAttr that changes what it captures holds its own
lock per call, serializing the handlers' calls. Not benchmarked.

M42 T8: a program linking `text/template` also gets per-type method
tables and thunks for template methods. `testdata/run/text_template.go`
built with `gbc build` (default flags): 655 KB text / 22.6 KB data (`go build`
of the same program: 2.8 MB / 67.5 KB). Templates are executed by
walking the parse tree; every value read rebuilds its path from the
root (a field chain costs one step per read), and method results are
kept in a per-execution list until `Execute` returns. Not benchmarked.

## Empty non-nil slices (M65, 2026-12-05)

`docs/design/0054-empty-slices.md`: an empty slice made by `make` or a
literal points at a static sentinel (no allocation, as before, when it
was `NULL`), and `gbc_free` compares its argument with the sentinel. The
cost is that comparison and one `mprotect` at start-up. Measured on a
shared 8-CPU machine (load 20-30 from other jobs), so the full
`bench/run.sh` table is noise-dominated: two M65 runs and one main
(31c3d27) run gave the same output for all 23 programs and run times
varying up to 2x in both directions between runs. An interleaved A/B
of the `-release` builds by the two compilers (best of 7, seconds):

| benchmark | main | M65 |
|---|---|---|
| binarytrees | 1.998 | 2.040 |
| mergesort | 0.486 | 0.487 |
| sorting | 3.319 | 3.318 |
| strings | 0.078 | 0.079 |
| tokenize | 0.350 | 0.363 |
| generics | 0.645 | 0.637 |
| textproc | 0.175 | 0.175 |
| maps | 0.386 | 0.390 |
| sieve | 0.111 | 0.111 |

Within 4% (binarytrees +2%, tokenize +4%, generics -1%), the spread of
repeated runs on this machine; max RSS unchanged (the sentinel's 4 KB
page is never touched).
