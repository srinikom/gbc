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
| M7 | Closures (`func`, `*func`, function values, deferred literals) | ✅ done |
| M7.1 | Method values (`x.M`, `&x.M`) | ✅ done |
| M8 | Interfaces (owned/borrowed, assertions, type switches, `error`) | ✅ done |
| M9 | Maps (owned `map[K]V`, entry borrows, insertion-order iteration) | ✅ done |
| M10 | Lifetime annotations (`[a lifetime]`, `ref[T, a]`, borrowing structs, `split`) | ✅ done |
| M11–M14 | see PLAN.md | ⏳ not started (rejected with `unsupported` diagnostics) |

## Test inventory

* `testdata/run/` — 32 programs, golden stdout, built with the leak check
  (including destructor-order and cleanup-path stress tests, slice views,
  closures, method values, interfaces, errors, maps, lifetimes and borrowing
  structs, and 8 runtime panic cases). 9 are marked
  `// gocompat` and are also run with the Go
  toolchain to check that GBC's output is identical (`TestGoCompat`).
* `testdata/fail/` — 29 programs, 305 `// ERROR category "message"`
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
  interface implementations).
* Unit tests: ownership predicates, constants, format parsing (types);
  place overlap, NLL acceptance/rejection, branch/loop liveness, diagnostic
  format (borrow); GC-free binary dependencies (driver).
* Robustness: `FuzzCompile` (several runs clean after fixes; the crash it
  found in M7 is kept as a corpus regression in
  `internal/driver/testdata/fuzz`), `TestMutations`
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
| closures (M7, comparator quicksort + generator) | 0.16 | 0.27 | 0.32 | 16896 | 17920 | yes |
| shapes (M8, dynamic dispatch + type switch + errors) | 0.26 | 0.11 | 0.11 | 1664 | 2176 | yes |
| maps (M9, string/int/struct keys, insert/lookup/delete; same source for both) | 0.24 | 0.42 | 0.57 | 58472 | 32000 | yes |
| tokenize (M10, borrowing tokenizer/iterator over a 30 MB buffer; Go twin uses slices/pointers) | 0.17 | 0.36 | 0.49 | 34020 | 107376 | yes |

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
| closures | 17264 | 14472 | 823728 | 2406413 | 1597602 |
| shapes | 22344 | 18648 | 877008 | 2428671 | 1613986 |
| maps | 21488 | 18568 | 827824 | 2413839 | 1601698 |
| tokenize | 17136 | 14472 | 823728 | 2406174 | 1597602 |

Compile pipeline (to C, all run fixtures): `BenchmarkCompile` ≈ 37 ms/op
at M5 (19 fixtures), ≈ 59 ms/op at M7 (22 fixtures, larger), ≈ 63 ms/op at
M8 (24 fixtures); at M9 (29 fixtures) the same machine, noisier that day,
measured ≈ 85 ms for the M8 tree and ≈ 104 ms for M9 — proportional to the
added fixtures; at M10 (32 fixtures) ≈ 125 ms, while the M9 and M10
compilers take the same time on the same 29 fixtures (≈ 101 vs ≈ 106 ms,
within noise). On the
original 19 fixtures the M6 and M7 compilers take the same time (≈ 53 ms per
`emit-c` pass including process start), so the increase is the new fixtures.
Benchmarks are performance evidence only, not evidence of memory safety.

## Known limitations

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
* Interfaces: owned interface values need a box (`&T{...}`); no interface
  equality, no consuming assertions (moving the dynamic value out), no
  `errors.Is/As`/`%w`; comma-ok assertions are shared-only and need a
  zeroable target; methods of interfaces cannot return references; nested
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
