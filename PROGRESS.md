# GBC progress

Last updated: 2026-11-13.

## Milestone status

| # | Milestone | Status |
|---|-----------|--------|
| M0 | Project skeleton | ✅ done |
| M1 | Core language | ✅ done |
| M2 | Ownership analysis | ✅ done |
| M3 | Cleanup (drop elaboration, Drop, defer, abort) | ✅ done |
| M4 | Verification infrastructure | ✅ done |
| M5 | Performance tracking | ✅ baseline recorded |
| M6 | Slice views (`view[T]`, `mutview[T]`, `copy`) | ✅ done |
| M7–M14 | see PLAN.md | ⏳ not started (rejected with `unsupported` diagnostics) |

## Test inventory

* `testdata/run/` — 21 programs, golden stdout, built with the leak check
  (including destructor-order and cleanup-path stress tests, slice views,
  and 6 runtime panic cases). 7 are marked `// gocompat` and are also run with the Go
  toolchain to check that GBC's output is identical (`TestGoCompat`).
* `testdata/fail/` — 19 programs, 127 `// ERROR category "message"`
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
  views through boxes/calls/defer, temporaries, type errors).
* Unit tests: ownership predicates, constants, format parsing (types);
  place overlap, NLL acceptance/rejection, branch/loop liveness, diagnostic
  format (borrow); GC-free binary dependencies (driver).
* Robustness: `FuzzCompile` (≈835k + 923k executions clean), `TestMutations`
  (every single-line deletion of every fixture).
* Sanitizers: all run fixtures pass under `-fsanitize=address,undefined`
  (`GBC_SANITIZE=1 CC=/usr/bin/gcc go test ./internal/driver -run TestRunFixtures`).

## Performance (2026-11-13, x86-64 Linux, gcc 11 -O2, go1.26.2)

`bench/run.sh` — same source compiled by GBC and by Go; GBC binaries run with
`GBC_LEAKCHECK=1` (any leak would fail the run).

| benchmark | gbc compile (s) | gbc run (s) | go run (s) | gbc max RSS (KB) | go max RSS (KB) | output match |
|---|---|---|---|---|---|---|
| binarytrees | 0.14 | 1.93 | 4.37 | 34048 | 35888 | yes |
| fib | 0.14 | 0.04 | 0.05 | 1280 | 2048 | yes |
| sieve | 0.12 | 0.11 | 0.12 | 20864 | 22016 | yes |
| strings | 0.16 | 0.11 | 0.13 | 12260 | 15016 | yes |
| mergesort (M6, views; Go twin uses sub-slices) | 0.16 | 0.49 | 0.53 | 32640 | 33920 | yes |

Binary sizes (bytes). GBC links libc dynamically by default; Go binaries are
static and include the Go runtime (scheduler, GC, type metadata). The
"static stripped" column links glibc statically for a like-for-like
comparison with Go's self-contained executables — almost all of its ~800 KB
is glibc (stdio/printf, locale), not GBC's runtime.

| benchmark | gbc | gbc stripped | gbc static stripped | go | go -s -w |
|---|---|---|---|---|---|
| binarytrees | 16976 | 14472 | 823728 | 2418497 | 1605794 |
| fib | 16608 | 14472 | 819632 | 2405543 | 1597602 |
| sieve | 16840 | 14472 | 823728 | 2405470 | 1597602 |
| strings | 21144 | 18568 | 827824 | 2419481 | 1605794 |
| mergesort | 17128 | 14472 | 823728 | 2405957 | 1597602 |

Compile pipeline (to C, all run fixtures): `BenchmarkCompile` ≈ 37 ms/op.
Benchmarks are performance evidence only, not evidence of memory safety.

## Known limitations

* Returned references are conservatively assumed to borrow from *all*
  reference arguments (no lifetime annotations yet).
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
  conflict (no `split` yet), and `copy(s, s[1:])` is rejected.
* Unbounded recursion overflows the C stack (SIGSEGV) instead of Go's
  "goroutine stack exceeds limit" fatal error.

## Log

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
