# 0059 — Goroutines started during initialization; init-only registries

Status: implemented (M90, 2026-12-05; accepted under the human's
delegation, 2026-12-05). Plan:
M90-package-init-order. The human decided (2026-12-05, progress
M86-set-once-globals "Decisions") the two points this design works
out: goroutines started during package initialization are **held until
`main` starts**, and registries filled by other packages' `init`
functions get **init-only registration** (`//gbc:registry`). Builds on
0010 (goroutines), 0013 (package-level variables), 0017 (scheduler),
0043 decision 3 and 0055 decision 4 (an `init` becomes an initializer).

## Motivation

1. **A soundness hole (found in M86).** A goroutine started by a
   package-level initializer or an `init` runs while later initializers
   still write their variables. 0013's dependency order does not follow
   calls through interfaces or function values, so nothing orders the
   goroutine's reads after those writes:

   ```go
   type R struct{}

   func (R) Run() { println(len(b)) } // reads b

   type Runner interface{ Run() }

   func start(r Runner) int { go func() { r.Run() }(); return 1 }

   var a = start(R{}) // starts the goroutine
   var b = build()    // initialized after a
   ```

   ThreadSanitizer reports the race on `b` (progress M86 Blockers,
   2026-12-05): a torn slice header pairs a pointer with another length.
   M86 only stopped its own rewrites from adding such initializers
   (0055 decision 4: an `init` that starts a goroutine never becomes an
   initializer); hand-written GBC and these Go shapes were still
   accepted.

2. **Registries.** `crypto.RegisterHash`, `image.RegisterFormat`,
   `database/sql.Register` and many libraries keep a package-level map
   or slice that importers fill from their `init` functions and that
   the program reads afterwards. The registry's package is initialized
   before its importers, so no initializer can compute the value (0055
   decision 4 keeps them rejected). Writes during initialization are
   harmless once initialization is single-threaded (decision 1) and
   nothing reads the registry until it is complete.

## Decisions

1. **Hold until main.** A goroutine started before `main` starts — by
   a `go` statement, `wg.Go`, or the runtime on the program's behalf (a
   `time.AfterFunc` callback, the `os/signal` dispatcher) — is not run:
   the runtime queues it and starts the queued goroutines, in the order
   they were started, after the last package's initialization and
   before the first statement of `main`. Initialization is therefore
   single-threaded: every initializer and `init` has finished, and its
   writes happen before (in the memory-model sense: the queue is
   handed over under a lock) everything a held goroutine does.
   * Both goroutine runtimes (0017 user-space scheduler, `-sched=threads`).
   * A held goroutine exists: `runtime.NumGoroutine()` counts it and a
     `sync.WaitGroup` it belongs to waits for it, from the `go`
     statement on, as in Go. It does not count as a live goroutine for
     deadlock detection until it starts.
   * Compatibility: Go starts such goroutines at once. A Go program can
     only observe the difference by waiting during initialization for
     something a held goroutine does (decision 2), or by timing.

2. **Initialization waiting for a held goroutine is a fatal error.**
   An initializer or `init` that blocks (channel operation, `select`,
   `WaitGroup.Wait`, `Mutex.Lock`, ...) until a goroutine it started
   does something would wait forever. The deadlock detector sees it
   (held goroutines are not live): the program stops with

   ```
   fatal error: all goroutines are asleep - deadlock!
   package initialization is waiting for a goroutine started during initialization; such goroutines start only when main starts (GBC)
   ```

   and exit status 2, Go's status for a deadlock. A wait the detector
   cannot see (a loop polling with `time.Sleep`, a network read) hangs.
   *Rejected alternatives:* starting the goroutines when initialization
   blocks (reopens the race: the remaining initializers run concurrently
   with them); a static rejection of every `go` reachable from
   initialization (cannot be complete through interfaces and function
   values); a run-time panic at each `go` executed during initialization
   (rejects the common, harmless "start a background worker in `init`").
   Go programs that wait in `init` for their own goroutine are rare.

3. **The translator relaxes 0055 decision 4 where the hold makes it
   sound.** An `init` that starts a goroutine may become the initializer
   of the variables it writes (one variable, M37; several, M61) and get
   helper twins (0055 decision 4), provided no `go` statement in it
   refers to those variables directly (its call's function, arguments
   or literal body): the goroutine runs after `main` starts, so it can
   only see the finished value. A package function started by `go f()`
   may read them (it reads the global after initialization), so it is
   not a "helper that reads the variable" and is not twinned. A `go`
   statement at the top level of such an `init` that starts a package
   function or a literal using no local variable, with constant
   arguments, moves into a new `init` after the initializer (when it
   ran during initialization is unobservable, the goroutine being
   held): otherwise the initializer would refer to the goroutine's
   function, which reads the variable, and 0013's order would report an
   initialization cycle (Go ignores references from an `init`). Other
   `go` statements stay in the initializer. The other
   conditions of 0043 decision 3 and 0055 decision 4 are unchanged.
   0055's rule P (a once function starts no goroutine) is unchanged: it
   is about running the once function early, not about races.

4. **`//gbc:registry`: init-only package-level registries.** A
   package-level variable of map or slice type marked

   ```go
   //gbc:registry
   var formats []format
   ```

   (in GBC syntax, the comment directly above its `var`; Go input: the
   translator infers it, decision 6) may be written during package
   initialization and is read-only afterwards. Its type follows 0013's
   rules for globals (Sync, no borrows, no function types). The rules,
   all checked by the compiler:

   * **(F) Forms.** A *registration function* of the registry is a
     package-level function (no receiver, no type parameters; an `init`
     function included) of the registry's package whose body writes it.
     Writes are
     only these statements in registration functions:
     `r[k] = v` (map insert, slice element store),
     `r = append(r, v, ...)`; their operands do not mention `r`
     otherwise. A registration function uses `r` only in those
     statements, in `len(r)` and in `_, ok := r[k]` / `_, ok = r[k]`
     (map membership): every value it reads is a copied `int` or `bool`,
     so no borrow of the registry exists outside a statement. Function
     literals inside it do not count as part of it.
   * **(W) Writes only during initialization.** No registration function
     may run after `main` starts: it is not reachable (below) from `main`,
     from any goroutine (`go` statements anywhere, including those
     executed during initialization: they run after `main` starts, by
     decision 1), from any method (a method can be called through an
     interface or by reflection), from any function literal or function
     used as a value, or from a `Drop` method. In practice: registration
     functions are called directly from `init` functions, package-level
     initializers, and functions only they call.
   * **(R) Reads only after initialization.** Every other use of the
     registry (any read, in any package; a registration function's own
     uses are covered by F) is in a function that is not reachable from
     package initialization: the initializers and `init` functions of
     every package, following direct calls, deferred calls, calls
     through interfaces (every method of that name), calls of function
     values and of functions the runtime may call back (every function
     used as a value and every function literal), `Drop` methods, the
     `Error` and `String` methods (panic messages), and every method
     once initialization reaches package `reflect`. `go` statements are
     not followed (decision 1). A function the analysis cannot place is
     treated as reachable.

   Reachability is a whole-program, over-approximating call-graph
   analysis on the IR, so it is checked when a program with `main` is
   compiled (`gbc build`, `run`, `test`); checking a package alone
   (`gbc check` of a library) checks rule F only.

   *Why it is sound.* By decision 1 initialization is single-threaded.
   Rule W puts every write before `main` starts; rule R puts every read
   after `main` starts, so no read races with a write and every borrow of
   the registry (a 'static one included, 0013) is taken after the last
   write. During initialization the only uses are F's statements, which
   hold no borrow beyond the statement, so a map insert or an append that
   moves the storage invalidates nothing. After `main` starts the
   registry is an ordinary read-only global.

   *Rejected alternatives.* A run-time "initializing" flag checked at
   each write (0055's rejected option (b)): it would still need the
   checker to prove that no borrow taken during initialization outlives a
   later write. A registry type with interior mutability frozen at
   `main` (option (c)): a new type in the checker, IR, codegen and
   runtime, for the same accepted programs.

5. **Diagnostics** (category `mutability`, user words):
   * a write outside a registration function:
     `cannot assign to formats: package-level variables are read-only after initialization; ...` (0013's message) followed by
     `(formats is a registry: only registration functions of its package, run during package initialization, write it)`;
   * F: `registry formats can be used by its registration function register only as formats[k] = v, formats = append(formats, ...), len(formats) or _, ok := formats[k]`;
   * W: `registration function register writes registry formats, but it may run after main starts: main calls load, load calls register`
     (the chain from the root: `main`, `a goroutine started at FILE:LINE`,
     `a method`, `a function value`, `a function literal`, `a Drop method`);
   * R: `registry formats is read by lookup, which may run during package initialization (before every registration is done): the initialization of package main calls setup, setup calls lookup; read it only after main starts`.

6. **Translator (Go input).** A package-level map or slice variable
   (not exported, declared alone, not guarded by a mutex — the mutex
   pattern keeps priority — and not a 0055 once variable) all of whose
   writes are rule F's statements in package-level functions of its
   package other than `init` (`crypto.RegisterHash`'s
   `hashes[h] = f`, `sql.Register`'s `drivers[name] = driver` with its
   `if _, dup := drivers[name]; dup { panic(...) }`, the classic
   `formats = append(formats, format{...})` of `image.RegisterFormat`)
   becomes a registry: the translator writes `//gbc:registry` above it
   in the GBC it compiles and passes the writes through; W and R are
   checked by the compiler on the whole program, at the Go positions.
   A variable an `init` writes stays with 0043/0055 (the `init` becomes
   its initializer, preferred since it needs no whole-program rule, or
   the rejection says why it cannot), and a helper only its package's
   `init` calls is still twinned (0055 decision 4); registries are what
   remains, typically registration functions other packages call. A
   `//gbc:registry` written in Go source pins it (then an `init` may
   register too): a
   variable it marks that does not have the shape is an error naming
   the write. `image.RegisterFormat`'s current form (an `atomic.Value`
   holding the slice) and `gob.Register` (a `sync.Map`) are not
   registries in this sense and keep their own limitations.

## Ownership invariants

* Before `main` starts exactly one goroutine runs user code (the main
  goroutine running initializers); after it starts, registries are never
  written. No data race on a package-level variable is introduced by
  initialization.
* A registry's storage is never borrowed while it can still change:
  uses during initialization are F's statements (no borrow survives the
  statement); every other use runs after the last write.
* Registries hold no borrows (0013's type rules), so writes cannot make a
  registry outlive what it points to.

## Accepted and rejected examples

```go
// package image (GBC syntax)
//gbc:registry
var formats []format

func RegisterFormat(name string, magic string) {
	formats = append(formats, format{name, magic})
}

func Formats() int { return len(formats) }   // read: after main only

// package png
func init() { image.RegisterFormat("png", "\x89PNG") }   // accepted

// package main
func main() { println(image.Formats()) }                // accepted
```

Rejected:

```go
func init() { image.RegisterFormat("gif", "GIF8"); println(image.Formats()) } // R: read during initialization
func main() { image.RegisterFormat("bmp", "BM") }                               // W: write after main starts
func init() { go image.RegisterFormat("x", "") }                                // W: a goroutine (held until main)
var reg = image.RegisterFormat                                                  // W: used as a value
func (T) Setup() { image.RegisterFormat("t", "") }                              // W: a method
func RegisterFormat(n, m string) { p := &formats; ... }                         // F: other use in a registration function
```

## Compatibility impact

* Goroutines started during initialization start when `main` starts;
  a program waiting for them during initialization stops with the fatal
  error of decision 2 (Go runs it).
* Go programs whose `init` writes package-level variables and starts a
  goroutine now translate (they were rejected since M86).
* Registries: Go programs that were rejected ("modified after
  initialization") now translate when they register only during
  initialization; registering after `main` starts or reading during
  initialization is still rejected, with the rule named.

## Unresolved questions

* `image.RegisterFormat`'s `atomic.Value` form, `gob.Register`'s
  `sync.Map`: out of scope (no GBC `atomic.Value`/`sync.Map`).
* Registries of function values (`crypto.RegisterHash` stores
  `func() hash.Hash`): 0013 rejects function types in globals; the
  thread-safe `func(sync)` types of 0048 could lift that later.
