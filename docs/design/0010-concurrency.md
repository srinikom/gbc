# 0010 — Concurrency: goroutines, channels, scoped goroutines

Status: implemented (M12). Builds on 0001 (ownership), 0004 (closures),
0008 (lifetimes), 0009 (panics).

## Motivation

Go programs use goroutines and channels pervasively, and the M14
translator needs a target for them. AGENTS.md requires that concurrency
stay disabled until ownership transfer and sharing rules are defined and
tested. This document defines them.

## Why GBC programs can be race-free with few rules

A data race needs two threads accessing the same memory, one of them
writing, without synchronization. In GBC, memory reachable by two threads
must be reachable through:

* an owned value — impossible: ownership is unique and there is no shared
  ownership (no reference counting, no package-level variables — M13
  later added globals that are read-only and must be Sync, 0013);
* a borrow — shared borrows never permit mutation (there is no interior
  mutability), and an exclusive borrow excludes every other access.

So it suffices to guarantee that **a borrow never outlives its referent
when it crosses to another thread**, and that the only types with
internal mutation reachable through a shared borrow — channels — are
internally synchronized. The two Rust-like properties become:

* **Send** (may be transferred to another goroutine that can outlive the
  current function): a type is Send iff it holds no borrow, i.e. it is not
  `ref`, `mut`, `view`, `mutview`, a borrowing `func`, a borrowing struct,
  or an aggregate containing one (`types.Borrows`). It is computed, never
  declared. Owning closures (`*func`) and owned interface values are Send:
  they cannot capture or hold borrows (0004, 0005). Owned interface
  values are also Sync: since 2026-11-22 a value converts to an owned
  interface only if it is both Send and Sync (so `arc[I]` and
  package-level `error` values cannot share a `cell`).
* **Sync** (`ref[T]` may be used from several goroutines at once): every
  GBC type in M12. Nothing could be mutated through a shared borrow,
  except channels, whose operations lock. Since M12.1/M12.2 both Send and
  Sync are computed structurally (mutexes, atomics, `cell`, `rc`, `arc`):
  see 0011 and 0012.

## Goroutines: `go`

```go
go worker(jobs, results)         // arguments are moved (Copy values copied)
go counter.Run(n)                // a by-value or *T receiver moves too
go fv(1)                         // fv an owning closure (*func(int)): moved into the goroutine
go func(id int) { ... }(i)       // literal: captures by move, like an owning closure
```

Go input (since M53) keeps Go's sharing of channels: where the program
uses a channel after passing it on, the translator passes a `clone`
(a new handle, below):

```go
func worker(jobs <-chan int, results chan<- int) {
	for j := range jobs {
		results <- j * 2
	}
	close(results)
}

func main() {
	jobs := make(chan int, 3)
	results := make(chan int, 3)
	go worker(jobs, results) // gbc translate -emit-gbc: go worker(clone(jobs), clone(results))
	for i := 1; i <= 3; i++ {
		jobs <- i
	}
	close(jobs)
	for r := range results {
		fmt.Println(r) // 2, 4, 6
	}
}
```

A slice captured by a `go` literal moves into it, where Go shares it:

```go
xs := []int{1, 2, 3}
done := make(chan bool)
go func() {
	fmt.Println(xs[0])
	done <- true
}()
<-done
fmt.Println(xs)
// main.go:13:2: error[translate]: cannot translate: xs is used after it was moved (at line 8); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 8 to copy here, which changes behavior if a copy is modified)
```

`wg.Go` (below) is the form that may borrow it.

* The arguments, the receiver and the callee are evaluated in the calling
  goroutine, as in Go, and their ownership moves to the new goroutine,
  which destroys them when the call returns. Results are discarded
  (destroyed).
* Every transferred value must be Send. A function literal in a `go`
  statement is an owning closure: it captures by move and may not capture
  borrows. Errors:
  * `go statement: argument xs (type view[int]) holds a borrow; the
    goroutine may outlive the borrowed data` — fix: pass an owned value,
    or use a `sync.WaitGroup` (below);
  * a method with a `ref`/`mut` receiver: the receiver would be borrowed;
  * a borrowing `func` value as callee.
* Interface method calls, builtins and `fmt` calls cannot be started
  directly (`go fmt.Println(x)`); wrap them in a literal.

## Channels

```go
ch := make(chan int)        // unbuffered
done := make(chan bool, 1)  // buffered
var out chan<- string       // nil channel; directional types as in Go
```

* `chan T`, `chan<- T`, `<-chan T`; `T` must be Send (the same rule as for
  slice elements). The zero value is a nil channel.
* **A channel value is an owned handle.** Assignment and argument passing
  move it. `clone(ch)` creates another handle to the same channel. The
  channel is freed when its last handle is destroyed; values still
  buffered in it are destroyed then. This is the only shared ownership in
  GBC, and it is explicit: an atomic count of handles, incremented by
  `clone` and decremented by destruction. A channel that (transitively)
  buffers a handle to itself is never freed — the leak checker reports it.
  Rationale: Go copies channel values implicitly; doing the same would be
  hidden reference counting (AGENTS.md). The M14 translator inserts
  `clone` where a Go program keeps using a channel it passed on.
* `chan T` converts implicitly to `chan<- T` and `<-chan T` (by move).
* **Operations use a shared borrow of the channel** — channels are Sync:
  `ch <- v` (moves `v` into the channel), `<-ch` and `v, ok := <-ch` (yield
  owned values), `close(ch)`, `len(ch)`, `cap(ch)`, `for v := range ch`,
  `select`. So they work through `ref[chan T]` too (`r <- v` auto-derefs,
  like method calls), which is how scoped goroutines share one channel.
* As in Go: sending on or closing a closed channel and closing a nil
  channel panic; receiving from a closed channel yields the zero value
  and `ok == false`; operations on a nil channel block forever.
* `select` supports send cases, receive cases (`case v := <-c`,
  `case v, ok := <-c`, `case x = <-c`, `case <-c`) and `default`. All
  channel operands and send values are evaluated on entry, in source
  order; one ready case is chosen at random. The send values of cases
  that are not chosen are destroyed (in Go they become garbage).

## Scoped goroutines: `sync.WaitGroup`

`go` cannot share borrowed data, because nothing bounds how long the
goroutine runs. `sync.WaitGroup`, with the `Go` method added in Go 1.25,
does:

```go
func sum(xs []int) int {
	var wg sync.WaitGroup
	results := make(chan int, 4)
	for w := 0; w < 4; w++ {
		wg.Go(func() {                  // may borrow xs and results
			s := 0
			for i := w; i < len(xs); i += 4 {
				s += xs[i]
			}
			results <- s
		})
	}
	wg.Wait()                          // the borrows end here
	close(results)
	total := 0
	for s := range results {
		total += s
	}
	return total
}
```

* `wg.Go(f)` starts `f` in a new goroutine; `wg.Wait()` blocks until every
  goroutine started by `wg.Go` has returned. Destroying a WaitGroup also
  waits (normal scope exit, early return, and unwinding after a panic).
* **The function literal passed to `wg.Go` may borrow.** Its loans are held
  by `wg` until `wg.Wait()` or the destruction of `wg`, so the borrow
  checker rejects any conflicting access in between: two goroutines
  mutating the same variable, the spawning function writing data a
  goroutine reads, or data destroyed before `wg`.
* **Captures.** The literal copies each variable of a Copy type that it
  does not modify, and moves each reference-typed variable (`mut[T]`,
  `mutview[T]`, `func`) that it does not assign, when `wg.Go` is called;
  it borrows every other variable (shared if it only reads it). A
  shared-callable closure (0004, 0032) that the literal only calls is
  borrowed shared rather than moved, so several goroutines may call it.
  The variables captured by a closure the literal captures (moved or
  borrowed), when that closure is a local bound to a literal, must be
  Send and Sync like the literal's own captures ("wg.Go: the goroutine
  cannot call read, which captures counts (type map[string]rc[int]): rc
  handles are not thread-safe ..."); before M37 a moved closure's
  captures were not checked. A `func` value whose environment is not
  known at the `wg.Go` literal (a `func` parameter, or a variable assigned
  more than once) may hold any closure, so a literal that captures it,
  directly or through a known closure, is rejected ("the goroutine cannot
  call f (type func() int): its captures are not known here"), like
  Rust's `dyn Fn`, which is not `Send`/`Sync`. Locals bound once to a
  named function have no environment and are shared-callable. (Since
  2026-11-21. Since M58, a thread-safe function value `func(sync, ...)`,
  like Rust's `F: Fn + Sync`, may be captured and called: 0048; Go
  input infers it for a function-typed parameter a `wg.Go` literal
  captures, or takes `//gbc:param work=sync`.) So the
  per-iteration `w` above is copied, and `xs`/`results` are shared borrows.
  A goroutine can get exclusive access to part of a slice by capturing a
  `mutview` produced by `split` (escape-hatch dialect, a `//go:build gbc`
  file: Go input infers `split` only for two halves defined by one
  statement, and a sub-slice reassigned in a loop is inferred as a shared
  view; docs/limitations.md):

  ```go
  rest := mut(out[:])
  for i := 0; i < n; i++ {
  	part, tail := split(rest, 1)
  	rest = tail
  	wg.Go(func() { part[0] = work(i) }) // part is moved into the goroutine
  }
  ```
* `sync.WaitGroup` may only be declared as a local variable
  (`var wg sync.WaitGroup`); it cannot be copied, moved, borrowed, stored
  in another value, or used other than through `wg.Go(func() {...})` and
  `wg.Wait()`. `wg.Add`/`wg.Done` are not provided: they cannot tie a
  goroutine's borrows to the WaitGroup. `defer wg.Wait()` is rejected as
  unnecessary (destruction waits).
* A WaitGroup kept in a struct, passed by handle or declared at package
  level is the separate counting kind `sync.CountingWaitGroup`
  (docs/design/0060-shared-waitgroup.md, M63): `Add`/`Done`/`Wait`, no
  loans, and its goroutines are plain `go` statements, which may not
  borrow.
* Why this is sound: the WaitGroup's destruction is the join point, and
  destruction is guaranteed on every exit path, including unwinding
  (landing blocks destroy borrowing values with `Drop` — WaitGroups —
  before any other local, so goroutines never see destroyed data). A
  WaitGroup cannot be leaked or moved: GBC has no `forget`, it is not Send
  (it holds borrows, so it cannot enter a channel or a `go` statement),
  and it cannot be stored anywhere.

## Runtime

* Each goroutine is an operating-system thread (pthreads, 8 MiB reserved
  stack, committed on use). Programs with many thousands of simultaneous
  goroutines are much heavier than in Go. *Superseded by M15
  (docs/design/0017-scheduler.md): goroutines are multiplexed onto
  `GBC_MAXPROCS` worker threads by a user-space scheduler on x86-64
  Linux; the thread runtime remains as `-sched=threads`. The language
  rules in this document are unchanged.*
* Panic state is per goroutine. A panic that is not recovered unwinds its
  goroutine (deferred calls, destructors), then the whole program prints
  `panic: <value>` and exits with status 2, as in Go; other goroutines are
  not unwound.
* When `main` returns, the program exits even if goroutines are running,
  as in Go.
* Deadlock detection: when every goroutine is blocked on a channel
  operation, `select` or `wg.Wait()`, the program prints
  `fatal error: all goroutines are asleep - deadlock!` and exits with
  status 2.
* Channels and the scheduler state are protected by one global lock (a
  simple, verifiable design; `select` needs no lock ordering). Fairness
  and throughput under heavy contention are below Go's.
* Allocation counters are per goroutine and summed when it exits.
  The leak check at the end of `main` first waits until every other
  goroutine has exited or is blocked forever; if some are still alive it
  is skipped with a note on stderr (their values are legitimately live).
* `-panic=abort` works as before; a panic in any goroutine exits.
* Under the leak check (`-leakcheck`), a goroutine that never blocks and
  never exits keeps `main` from finishing (the check waits for
  quiescence).
* `gbc build -tsan` builds with ThreadSanitizer (`GBC_SANITIZE=thread` in
  the fixture tests). GCC's TSan rejects the high-entropy address layouts
  of recent Linux kernels; run such binaries with `setarch -R` (the test
  harness does).

## Implementation

* Checker (`internal/types/conc.go`): channel types (elements must be
  Send), operations through references, `go` Send checks, `select`,
  `sync.WaitGroup` declarations and `Go`/`Wait` calls.
* IR (`internal/ir/lower_conc.go`): `Go`, `WGWait` and `Select`
  statements; channel builtins (`makechan`, `chansend`, `chanrecv`,
  `chanrecv2`, `close`); `wg.Go` literals become `MakeClosure{Spawn}`
  with per-capture `ByVal`; `select` evaluates operands into scope
  temporaries (unchosen send values are destroyed with the scope) and
  dispatches on the chosen index.
* Borrow checker: a `Go` statement with a WaitGroup moves its closure's
  loans into the loan set of the WaitGroup local; `WGWait` empties it.
* Codegen (`internal/codegen/conc.go`): one entry function and argument
  block per `go` statement; `wg.Go` closures live in a heap block that
  also holds the copied/moved captures and is freed when the goroutine
  returns. Programs using concurrency compile with `GBC_THREADS` and link
  with `-pthread`; others do not pay for thread-local state.
* Runtime (`gbc_rt.h`, `GBC_THREADS`): Go-style wait queues (sudogs) for
  channels and `select` under the global lock, a condition variable per
  goroutine (with `-sched=threads`; the M15 scheduler switches to the
  worker's scheduler context instead, 0017), deadlock detection by counting blocked goroutines.

## Verification

* Run fixtures `testdata/run/conc_*.go` (one also valid Go, identical
  output under `go run`): pipelines, worker pools with `clone`, buffered
  values destroyed with the last handle, unchosen `select` sends
  destroyed, `split` + `wg.Go`, WaitGroup reuse, goroutine methods and
  `*func` values, recovered channel panics, a panic unwinding through a
  WaitGroup, goroutine panic (status 2), deadlock (status 2), abort mode.
  All pass under the leak check, 30 repeated runs, ASan/UBSan and TSan.
* Fail fixtures `testdata/fail/concurrency*.go`.
* `TestNoGCDependencies` links a concurrent program: libc + pthreads only.

## Ownership interaction, precisely

* `go` statement: operands are moves (Copy: copies) in the calling
  function; the borrow checker sees an ordinary consuming use.
* Channel operations: a read of the channel place (or of `*r`); a send
  moves the value; a receive initializes its destination.
* `wg.Go(lit)`: the closure value is created as for a borrowing literal
  (loans on the borrowed variables; copied and moved captures are reads
  and moves) and its loans are added to the loans held by `wg`. `wg` is a
  borrowing value with a destructor, so it keeps its loans live until it
  is destroyed (0008), at every panic point too (0009). `wg.Wait()` empties
  the set of loans `wg` holds.
* Unsafe programs rejected at compile time (fixtures in
  `testdata/fail/concurrency*.go`): sending or capturing a borrow in `go`;
  borrowed channel elements; use after moving into `go` or sending;
  two `wg.Go` goroutines mutating one variable; writing data a goroutine
  reads before `wg.Wait()`; data destroyed before its WaitGroup; misuse
  of `sync.WaitGroup` values.

## Compatibility impact

* Go programs that pass channels to several goroutines need `clone`;
  goroutine literals that share variables by reference need `wg.Go` (or a
  rewrite to channels). The M14 translator does both where possible.
* `wg.Add(1); go func() { defer wg.Done(); ... }()` must become
  `wg.Go(func() { ... })` (Go ≥ 1.25 accepts the same code). The
  translator does this for the shapes of 0016 "WaitGroups" (extended
  in M61, 0043 decision 7); a WaitGroup shared with goroutines through a
  struct or a pointer stays rejected (a soundness decision recorded in
  progress/M61-translator-corpus-gaps.md).
* Not provided in M12: `sync.Mutex`/`RWMutex`/`Once`, `sync/atomic`
  (M12.1: a `mutex[T]` whose lock yields a guard), `context`, timers and
  `time.After`, `runtime.Gosched`/`GOMAXPROCS`, unbounded goroutine counts
  at Go's cost.

## Unresolved questions

* ~~Green threads (M:N scheduling with growable stacks) for very large
  goroutine counts, and for handoff latency: an unbuffered ping-pong is
  ≈ 10× slower than Go (futex wake-ups per handoff; a bounded spin before
  sleeping was tried and made it slower under the global lock).~~ M15:
  M:N scheduling with fixed-size stacks (0017).
* ~~Mutexes, atomics~~ (M12.1, 0011) and condition variables.
* Per-channel locking if the global lock shows up in benchmarks.
