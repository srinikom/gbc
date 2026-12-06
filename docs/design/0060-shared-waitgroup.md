# 0060 — A counting WaitGroup shared through arc

Status: implemented (M63, 2026-12-05; accepted under the human's delegation the same day). Plan:
M63-shared-waitgroup. The human decided (2026-12-05, progress
M61-translator-corpus-gaps "Decisions"): option (b) of 0043 decision 7,
a counting WaitGroup whose goroutines may not borrow, shared through
`arc`. Builds on 0010 (goroutines, the scoped `sync.WaitGroup`), 0011
(Send/Sync, atomics), 0012 (`arc`), 0013 (package-level variables),
0016 (translator, `-rc`), 0040 (`//gbc:shared`), 0043 decision 7
(the `wg.Go` rewrite), 0046 (handles cloned for goroutine literals).

## Motivation

GBC's `sync.WaitGroup` is scoped (0010): a local whose `wg.Go`
goroutines may borrow, because its `Wait` (or its destruction) is the
join point the borrow checker relies on. It cannot be stored, passed or
counted by hand, so Go code that keeps a WaitGroup in a struct field
(`errgroup.Group.wg`, `singleflight`'s `call.wg`, worker pools), passes
it by pointer (`go worker(i, &wg)`, the most common tutorial shape) or
declares it at package level is rejected ("GBC WaitGroups only run
goroutines with wg.Go"). The goroutines such a WaitGroup counts are not
scoped by any variable the checker sees: its `Wait` is a run-time event,
not a lexical end of a borrow.

Rust has the same split: `std::thread::scope` (scoped, may borrow) and
counting primitives (`Arc<Barrier>`, a counter and a condition variable
behind an `Arc`) whose threads must be `'static`. This design adds the
second kind.

## Decisions

1. **A new type, `sync.CountingWaitGroup`.** GBC syntax spells the
   counting kind separately; `sync.WaitGroup` keeps 0010's meaning.
   Methods: `Add(delta int)`, `Done()`, `Wait()`, each taking a shared
   borrow of the WaitGroup for the call only (interior mutability, as
   for `atomic.Int64`), so they work through any shared access: a
   field, a `ref`, an `arc` handle, a package-level variable. Its zero
   value is ready to use (`var wg sync.CountingWaitGroup`, or the empty
   literal `sync.CountingWaitGroup{}`). It is Send and Sync, not Copy,
   not cloneable (a copy would split the counter, Go vet's
   `copylocks`), not comparable or printable, and destroying it has no
   effect. It may appear anywhere a Sync value may: locals, fields,
   arrays, `arc[...]`, package-level variables. It has no `Go` method.

2. **Go's semantics.** `Add` adds `delta` to the counter; a counter that
   becomes negative panics with Go's message `sync: negative WaitGroup
   counter`. `Done` is `Add(-1)`. `Wait` returns when the counter is
   zero (at once if it is); any number of goroutines may wait at once,
   and all are woken when the counter reaches zero. A WaitGroup may be
   reused once its `Wait` calls have returned. Deadlock detection
   covers goroutines blocked in `Wait`. Difference (class 1, a race in
   the Go program): Go sometimes detects `Add` racing with `Wait` at
   counter zero and panics ("WaitGroup misuse"); GBC does not detect it:
   a `Wait` that started while the counter was positive returns once it
   has reached zero.

3. **No lifetime guarantee, so no borrowing goroutines.** The counting
   WaitGroup holds no loans and `Wait` ends none: the borrow checker
   never consults it. The goroutines it counts are started by ordinary
   `go` statements, whose callee, receiver, arguments and captures must
   be Send (hold no borrow, 0010); a goroutine therefore owns what it
   uses or shares it through `arc` or a package-level variable. Waiting
   for borrowing goroutines stays the job of the scoped
   `sync.WaitGroup` and `wg.Go`. Nothing here relaxes a rejection.

4. **Translator: which Go WaitGroups count.**
   * A package-level `var wg sync.WaitGroup` becomes a
     `sync.CountingWaitGroup` global (Sync, so 0013 accepts it; calls
     take a shared 'static borrow).
   * A struct field of type `sync.WaitGroup` becomes a
     `sync.CountingWaitGroup` field (decision 5 shares the struct).
   * `*sync.WaitGroup` (a parameter, result, field or variable) becomes
     `arc[sync.CountingWaitGroup]`, an owned handle; a local `var wg
     sync.WaitGroup` whose address is taken (`&wg`) becomes
     `wg := arc(sync.CountingWaitGroup{})`, and `&wg` the handle (cloned
     when used afterwards, as for `-rc` handles).
   * Any other local `sync.WaitGroup` keeps 0043 decision 7: it is
     rewritten to `wg.Go` or rejected with the same messages.
   * An embedded `sync.WaitGroup` field (promoted `Add`/`Wait`) is
     rejected: "cannot translate: an embedded sync.WaitGroup ...; name
     the field".

5. **Translator: structs that hold a WaitGroup are shared through
   `arc[T]`.** A struct type with a `sync.WaitGroup` field is reached by
   its goroutines through a pointer; GBC shares it as `arc[T]`, the
   lock-free sibling of `//gbc:shared sync`'s `arc[mutex[T]]` (a lock
   around the whole struct would deadlock: `Wait` would hold the lock
   that its goroutines' `Done` needs). Inferred from the type
   declaration, no directive, the same in every package that uses the
   type: `*T` becomes `arc[T]`, `&T{...}` and `new(T)` become
   `arc(T{...})`, a copy of the pointer clones the handle, and field
   and method accesses go through the handle without a guard (an
   `arc` derefs to a shared borrow). Consequently the struct's fields
   are read-only through a handle: a field that goroutines change must
   be synchronized in Go anyway, and GBC asks for it explicitly (a
   `sync.Mutex` field with `//gbc:guards`, an atomic, a channel); an
   unsynchronized write is GBC's error ("cannot assign ... through a
   shared reference"). A type with a WaitGroup field marked
   `//gbc:shared` or `//gbc:shared sync` is a directive error naming
   this rule. A value-typed local of such a type whose address is taken
   (`var g Group; g.Go(...)`) keeps the `-rc` message: allocate it with
   `&T{...}`.

6. **Translator: `go h.M(args)` on a handle.** A `go` statement calling a
   pointer-receiver method of an `arc[T]`-shared type through a handle
   (`go p.worker(results)`), which GBC rejects because the method
   borrows its receiver, becomes `go func() { p.M(args) }()`: the
   literal owns its own clone of the handle (0046 decision 2), and the
   arguments are captured when the `go` statement runs, as Go evaluates
   them. Only when every argument is a constant, a variable or a field
   selection (no call, receive or conversion that could run on the new
   goroutine instead of the caller); otherwise GBC's error stands.

## Examples

Accepted (GBC syntax):

```go
type Pool struct {
	wg   sync.CountingWaitGroup
	jobs chan int
	out  chan int
}

func (p ref[Pool]) work() {
	defer p.wg.Done()
	for j := range p.jobs {
		p.out <- j * j
	}
}

func main() {
	p := arc(Pool{jobs: make(chan int, 8), out: make(chan int, 8)})
	for i := 0; i < 3; i++ {
		p.wg.Add(1)
		q := clone(p)
		go func() { q.work() }()
	}
	for i := 1; i <= 4; i++ {
		p.jobs <- i
	}
	close(p.jobs)
	p.wg.Wait()
	close(p.out)
	// ... 30
}
```

Accepted (Go, translated):

```go
var done sync.WaitGroup // package level: a CountingWaitGroup

func worker(id int, wg *sync.WaitGroup, out chan<- int) { // wg arc[sync.CountingWaitGroup]
	defer wg.Done()
	out <- id * id
}

func main() {
	var wg sync.WaitGroup // &wg below: wg := arc(sync.CountingWaitGroup{})
	out := make(chan int, 3)
	for i := 1; i <= 3; i++ {
		wg.Add(1)
		go worker(i, &wg, out) // a clone of the handle
	}
	wg.Wait()
}
```

Rejected:

```go
var wg sync.CountingWaitGroup
xs := []int{1, 2, 3}
wg.Add(1)
go sum(xs[:], &wg)   // error[lifetime]: go statement: argument xs[:] (type view[int]) holds a borrow; ...
go func() { _ = *r }() // r a ref parameter: error[lifetime]: owning closure cannot capture r (type ref[int]) ...
wg.Wait()            // ends no borrow

w2 := clone(wg)      // error[type]: cannot clone value of type sync.CountingWaitGroup
wg.Go(func() {})     // error[type]: wg.Go undefined (type sync.CountingWaitGroup has methods Add, Done and Wait)
var s sync.WaitGroup
s.Add(1)             // unchanged (0010): s.Add is not supported ...
```

Panics as Go: `wg.Done()` on a zero counter: `panic: sync: negative
WaitGroup counter`.

## Ownership invariants

* A counting WaitGroup holds no loans; `Add`, `Done` and `Wait` borrow
  it shared for the call. No loan's end depends on a counter.
* Every goroutine it counts satisfies 0010's `go` rule (Send, no
  borrow), checked by GBC on the translated program.
* The WaitGroup's memory is reached from other goroutines only through
  owners: an `arc` handle each goroutine owns, or a 'static global. So
  it is alive while any goroutine can call `Done`; a goroutine in
  `Wait` holds a shared borrow, so it cannot be moved or destroyed while
  waited on; the `Done` that wakes the waiters holds its own borrow.
* All state changes are atomic or under the scheduler lock (Sync).

## Compatibility impact

* GBC syntax: a new type; no existing program changes meaning.
* Translated programs: WaitGroups in fields, behind pointers and at
  package level now translate; structs holding one become `arc[T]`
  (their pointer copies are handles, their fields read-only through
  handles). Local WaitGroups not address-taken are unchanged (0043).
* Run time: one 64-bit atomic word (counter and waiter count) and a
  waiter list per WaitGroup; `Add`/`Done` take the scheduler lock only
  when the counter reaches zero with waiters, as Go.

## Unresolved questions

* `wg.Go(f)` on a counting WaitGroup (Go 1.25 code calling it on a
  field): needs an owning, Send `f`; not provided here.
* Value-typed locals of arc-shared types (`var g errgroup.Group`) and
  `sync.Once` / plain error fields written by goroutines
  (`errgroup.Group.err`): need `&T{}` allocation inference and a mutex
  (M86's set-once cell, or `//gbc:guards`).
* Go's misuse panics (decision 2) are not reproduced.
* A function parameter that a counted goroutine calls (errgroup's
  `Go(f func() error)`) stays a borrowing `func` value: owning function
  parameters are a separate translator gap (the fixtures use an
  interface value instead).

## Implementation (M63, 2026-12-05)

Checker: kind `CountWG` (internal/types), methods through `syncCall`,
`defer wg.Done()` of a counting WaitGroup (its receiver is borrowed at
the `defer`), `go wg.Wait()` rejected as `go` of any sync method. IR
builtins `cwg.Add`/`cwg.Done` (panic points) and `cwg.Wait`; runtime
`gbc_cwg_add`/`gbc_cwg_wait` (runtime/gbc_rt.h). Translator:
internal/translate/countingwg.go (arc types join the `-rc` machinery
of rc.go without guards; `&wg` of an address-taken local is its handle,
cloned by the repair). Fixtures: testdata/gbcsyntax/run/counting_waitgroup*.go,
testdata/gbcsyntax/fail/counting_waitgroup_{types,move}.go,
testdata/run/counting_wg_{pointer,fields}.go (gocompat),
testdata/translate/countingwg.go, testdata/translate/fail/counting_wg_*.go.
