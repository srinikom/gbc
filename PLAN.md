# GBC plan

GBC compiles a subset of Go syntax with Rust-style ownership and borrow
checking to native code (via C) with deterministic cleanup and no garbage
collector. Semantics: `docs/design/0001-ownership-model.md`. Architecture:
`docs/design/0002-architecture.md`. Status of each milestone: `PROGRESS.md`.

## Milestones

| # | Milestone | Scope | Exit criteria |
|---|-----------|-------|---------------|
| M0 | Project skeleton | Go module, phase packages, CLI, design docs | `go vet`, `go test ./...` run |
| M1 | Core language | scalars, strings, structs, arrays, slices, owning boxes, functions, methods, multiple results, control flow, constants/iota, `fmt` subset | run fixtures match goldens and real Go where compatible |
| M2 | Ownership analysis | moves, partial moves, init tracking, `ref[T]`/`mut[T]`, NLL borrow checking, reborrows, returned references, mutability | fail fixtures cover every diagnostic category with spans |
| M3 | Cleanup | drop elaboration on every exit path, user `Drop`, `defer`, abort-on-panic | leak check + ASan/UBSan clean on all run fixtures; destructor order fixtures |
| M4 | Verification infrastructure | fixture harness, Go cross-check, fuzzing, mutation tests, GC-free dependency test | all automated |
| M5 | Performance tracking | benchmark programs vs Go, compile-time benchmark | numbers recorded in PROGRESS.md |
| M6 | Slice views | `view[T]`/`mutview[T]` borrowed sub-slices (`s[a:b]`, `mut(s[a:b])`), `copy`, invalidation on growth — `docs/design/0003-slice-views.md` | proposal + fixtures |
| M7 | Closures | borrowing `func` closures, owning `*func` closures (`&func`), named functions as values, `defer func(){}` — `docs/design/0004-closures.md` | proposal + fixtures |
| M7.1 | Method values | `x.M` as a closure capturing the receiver per receiver kind | proposal + fixtures |
| M8 | Interfaces | owned interface values (from boxes), borrowed `ref[I]`/`mut[I]`, `mut`-marked mutating methods, embedding, borrowing assertions and type switches, `error`/`any`/`errors.New`/`fmt.Errorf`, `Error`/`String` printing — `docs/design/0005-interfaces.md` | proposal + fixtures |
| M9 | Maps | owned hash map with borrow rules for lookups/iteration | proposal + fixtures |
| M10 | Lifetime annotations | `[a lifetime]` parameters, `ref[T, a]`, borrowing structs, precise returned-reference provenance, multiple reference results, `split`, reference-returning closures/function values/interface methods — `docs/design/0008-lifetimes.md` | proposal + fixtures |
| M11 | Panic unwinding ✅ | cleanup on panic (deferred calls, destructors), `recover`, `-panic=abort` — `docs/design/0009-panics.md` | proposal + fixtures |
| M12 | Concurrency ✅ | Send (no borrows) transfer rule, goroutines as OS threads, owned channel handles with explicit `clone`, `select`, scoped goroutines via `sync.WaitGroup.Go` — `docs/design/0010-concurrency.md` | proposal, compile-fail tests for sharing, then enable |
| M12.1 | Synchronization ✅ | `mutex[T]` with lock guards, atomics; the first explicitly Sync types | proposal + fixtures |
| M12.2 | Shared ownership ✅ | explicit `rc[T]` (non-atomic, not Send) with weak references for cycles, `arc[T]` (atomic, Send) for goroutines (`arc[mutex[T]]` for shared mutable state); cost, cycle and thread-safety contract documented; checked mutable cell type as a separate decision | proposal + fixtures, leak checker reports cycles |
| M13 | Packages & stdlib | multi-package builds, GC-free subset of `strings`, `strconv`, `os` | audit for GC dependencies |
| M13.1 | Packages ✅ | go.mod import resolution, one package per directory, exported names, cross-package types/methods/interfaces/lifetimes, package-level variables (read-only, Sync, 'static borrows), Go initialization order, `init`, reverse destruction at exit, import/initialization cycles rejected, unreachable functions not emitted — `docs/design/0013-packages.md` | proposal + multi-package fixtures (one checked against `go run`) |
| M13.2 | Standard library I ✅ | `strings`, `strconv`, `math`, `unicode/utf8`, `unicode`, `sort`/`slices` written in GBC and embedded (compiled only when imported); generic library functions as built-ins with fixed GBC signatures; `&"literal"` borrows; error identity, sentinel errors, `errors.Is`; `append(dst, src...)` — `docs/design/0014-stdlib.md` | proposal; differential tests vs Go (generated inputs); destructor-counted sort with panicking comparator; GC audit |
| M13.3 | Standard library II ✅ | `os` (Args, Exit, Getenv, ReadFile, WriteFile, files closed on drop), `io`, `bufio` (borrowing Scanner, Reader, Writer), `time` (Now, Since, Duration, Sleep), `fmt.Fprint*` — `docs/design/0015-stdlib-io.md` | proposal; fd counters for file cleanup; differential tests vs Go; GC audit |
| M14 | Go → GBC translator ✅ | source-to-source tool that rewrites ordinary Go into GBC: infer `view`/`mutview` for `[]T` parameters that are only read or written in place, insert `[:]`, `&`/`mut(...)` borrows and `clone` where needed, and report constructs with no GBC equivalent; patterns for sort comparators, `wg.Add`/`Done` → `wg.Go`, `sync.Mutex` → `mutex[T]`, mutable globals → atomics / initializer functions, interface boxing; opt-in `-clone` and `-rc` (`rc[cell[T]]`) — `docs/design/0016-translator.md` | proposal; translated corpus compiles and matches `go run` output |
| M15 | User-space scheduler ✅ | goroutines multiplexed onto `GBC_MAXPROCS` worker threads: assembly context switch, mmap'd fixed-size stacks with guard pages, per-goroutine panic/alloc state, global run queue + per-worker runnext with spinning workers, timers for `time.Sleep`, syscall handoff for blocking I/O, unchanged deadlock detection, ASan/TSan fiber annotations, `runtime` package, `-sched=threads` and `-stack` — `docs/design/0017-scheduler.md` | proposal; all concurrency fixtures pass on both backends; new stress/overflow/sleep fixtures; ASan/TSan clean; pingpong ≤ 2× Go |
| M16 | Labels and `goto` ✅ | labeled `break`/`continue` (loops, `switch`, `select`), labeled statements, `goto` with Go's restrictions (no jump over declarations or into blocks); backward jumps destroy the locals they leave; drop elaboration and NLL liveness over the new edges; translator passes them through | proposal; run fixtures checking destructor order on every jump; fail fixtures for borrows live across a back-jump; leak check + ASan clean |
| M17 | Variadic functions ✅ | `func f(xs ...T)` and `f(s...)`; decide owned `[]T` (arguments move in, freed on return) vs borrowed `view[T]` over a temporary array; non-Copy arguments moved into the temporary and cleaned up on panic; `...` with views and `mut` views; user-written `Printf`-style wrappers over `any` | proposal with the owned-vs-borrowed decision; fixtures for moves, borrows and cleanup; translator maps Go variadics |
| M18 | Named results ✅ | named result variables (zero-initialized; types without a zero value must be assigned before every return); bare `return`; deferred closures that read and modify results after `return` (results stored, deferred calls run, then handed over); `recover` setting results; remove the zero-value restriction on `recover` where named results provide the values | proposal; fixtures for bare returns, defer-modified results, `recover` returning errors, `Drop` result types; cleanup counted on every path |
| M19 | Struct embedding ✅ | embedded `T` and `*T` (owning box) fields; promoted fields and methods borrowing only the embedded field (disjoint from sibling fields); promotion through `ref`/`mut` receivers and nil boxes (panic); interface satisfaction via promoted methods, including `mut`-marked ones; ambiguity and shadowing rules as in Go; embedded `Drop` is not the outer type's destructor; embedded interfaces in structs; translator forwards embedded methods | proposal; fixtures for disjoint borrows, promotion depth, interface satisfaction, destruction order; translator corpus entries |
| M20 | `defer` in loops ✅ | per-frame growable deferred-call list (runtime storage, LIFO, run on return and while unwinding); deferred arguments' loans held to function exit across iterations (conflicting `mut` borrows on later iterations rejected); values moved into deferred calls destroyed exactly once after the calls; `defer` of arbitrary function values | proposal; fixtures for loop-deferred cleanup order, panics mid-loop, borrow conflicts across iterations; leak check + ASan clean; benchmark the cost of the list |
| M21 | Generics ✅ | type parameters on functions and types with ownership-aware constraints (copyability, cloneability, `Drop`, Send/Sync, lifetime bounds or a ban on borrow type arguments); move/copy/cleanup decided per instantiation; monomorphized C with deterministic names; Go type sets (`~int \| ~float64`), `comparable`, constrained methods; generic `sort`/`slices` rewritten as library code; translator support | proposal (largest open design: constraint vocabulary, borrow type arguments, interaction with boxed interfaces); compile-pass/fail fixtures per constraint; code-size and compile-time tracking |

## Decisions needed (open)

Done: M16 (`docs/design/0018-labels.md`; also `fallthrough`), M17
(`0019-variadics.md`: `...T` is a borrowed view, `f(s...)` borrows `s`;
basic values box implicitly into interfaces; run-time `fmt` formats),
M18 (`0020-named-results.md`: assign, run deferred calls, then move into
the result; results without a zero value start uninitialized), M19
(`0021-embedding.md`: promoted selectors become explicit field paths, so
borrows touch only the embedded field; promoted methods work as method
values; embedded boxes move out like any field), M20
(`0022-defer-loops.md`: one heap-grown list per call, used only by
functions with a loop defer; per-iteration loans accepted and held until
the list drains; function values move into the deferred call), M21
(`0023-generics.md`: monomorphization; definition-site checking with
archetypes, so an unconstrained `T` may own resources; constraints `any`,
`comparable`, new `copyable`, Go type sets and methods; type arguments
must be owned types, no lifetime parameters on generic declarations;
`cmp` package; translator keeps type parameters). All milestones of the
M16–M21 plan are done; open follow-ups are listed in the design docs'
"Limitations" sections (borrowing generics, constraints referring to
type parameters, generic function values).

## Decisions made

* M15 (accepted recommendations): the user-space scheduler is the
  default runtime (`-sched=threads` kept); 256 KiB goroutine stacks
  (`-stack`, `GBC_STACK`); cooperative scheduling plus
  `runtime.Gosched`; `runtime` offers `Gosched`, `NumGoroutine` and a
  query-only `GOMAXPROCS`.

* M13 (accepted recommendations): package-level variables are read-only
  after initialization (stricter than first proposed: `init` cannot
  assign them either) and must be Sync; mutable globals use atomics or
  `mutex[T]`; destroyed in reverse initialization order at exit when no
  other goroutine is alive. Generic library functions (`sort.Slice`,
  `slices.*`) become compiler built-ins with GBC signatures; error
  identity comparison (`err == ErrX`) plus `errors.Is`, no `errors.As`;
  full `unicode/utf8` and table-driven `unicode`. Stdlib packages are
  written in GBC with narrow extern declarations allowed only there.
  Order: M13.1 → M13.2 → M13.3.
* M12.1: `mutex[T]`/`rwmutex[T]` own their data; `Lock` needs a shared
  borrow and returns a guard used like `mut[T]` that unlocks when
  destroyed or on `g.Unlock()`; no poisoning (Go semantics), no
  reentrancy (self-deadlock is reported); Go's typed atomics only,
  sequentially consistent; plain `sync.Mutex` rejected (the translator
  rewrites it). Send/Sync computed structurally; wg.Go captures need
  Send and Sync (conservative).
* M12.2: shared ownership is explicit: `rc[T]` (non-atomic, neither Send
  nor Sync, nil-able), `weak[T]` (`weak(r)`, `w.Upgrade()`), `cell[T]`
  (run-time checked `Borrow`/`BorrowMut`, panics on conflict, Send but not
  Sync), `arc[T]` (atomic counts). Shared data is read-only; `clone(r)`
  adds a handle; cycles leak (no collector; the leak checker reports
  them). Non-Send values cannot be captured by owning closures or put in
  interface values, whose types do not record it.

* M12: a type is Send iff it holds no borrow; every type is Sync (no
  interior mutability except internally locked channels). `go` moves its
  operands; `go` literals capture by move. Channels are owned handles
  (atomic handle count, `clone(ch)` explicit; buffered values destroyed
  with the last handle). Scoped goroutines use Go 1.25's
  `sync.WaitGroup.Go` (instead of the `sync.Scope` API first proposed):
  the WaitGroup holds its goroutines' loans until `Wait` or destruction,
  is local-only, and has no `Add`/`Done`. Runtime: pthreads, one global
  scheduler lock, deadlock detection, unrecovered goroutine panic exits 2.

* M11: panics unwind by default via explicit unwind edges (flag checks
  after calls, direct jumps from runtime checks), `-panic=abort` opts out;
  a panic in a deferred call replaces the current one (Go), a panic
  escaping `Drop` aborts (implemented for every destructor call, not only
  while unwinding — see 0009); `recover` only in deferred literals of
  functions whose results have zero values; a recovering function returns
  the results its `return` set (Go), zero values otherwise.

* M10: lifetimes are declared as `[a lifetime]` type parameters and used as
  `ref[T, a]`; elided lifetimes keep the pre-M10 "borrows from all
  reference arguments" rule; borrowing structs may declare `Drop`
  (destruction counts as a use); `split(v, i)` splits a view/mutview.

* M9: maps are owned (moved, `clone` deep-copies); lookups borrow the key,
  inserts move it; `&m[k]` / `mut(m[k])` borrow entries (a loan on the
  whole map); writes through `m[k].f` panic on a missing key; nil-map
  inserts panic as in Go; iteration is in insertion order and holds a
  borrow of the map for the loop (`range mut(m)` for mutable values);
  `fmt` sorts keys like Go. Keys: booleans, numbers, strings, and
  arrays/structs of them.

* M7.1: `x.M` is a borrowing closure over the receiver place (exclusive
  for `mut[T]` receivers and mutating interface methods); `&x.M` is an
  owning `*func` that moves or copies the receiver. By-value receivers
  need Copy types; methods returning references and `Drop` cannot be
  values; method expressions (`T.M`) stay unsupported.

* M8: mutating interface methods are marked with a leading `mut`
  parameter (`Inc(mut)`); owned interface values come only from boxes;
  assertions and type switches borrow (`x.(T)` is `ref[T]`, `x.(*T)` is
  the same); `error`, `any`, `errors.New` and `fmt.Errorf` (no `%w`) are
  included, `errors.New` via a GBC source prelude. Temporaries of
  `if`/`switch` init statements live until the end of the statement.

* M7: owning closures are `&func…` with type `*func(…)`; one borrowing `func`
  type (moves, reborrowed at calls); deferred literals are created at exit
  (Go semantics for captured values).
* M6: views are spelled `view[T]` / `mutview[T]`; string slicing keeps
  copying; `split` is deferred. Direct Go compatibility of view-using code is
  not a goal because existing Go code will go through the M14 translator.
