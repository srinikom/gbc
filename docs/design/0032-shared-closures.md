# 0032 — Shared-callable closures, recursive closures, fmt function values

Status: implemented (M37, 2026-11-21). Builds on 0004 (closures), 0010 (scoped
goroutines), 0019 (variadics), 0014 (fmt).

## Motivation

Running Go by Example through `gbc translate` (M37) found three ordinary
Go shapes that GBC itself rejects, so no translation can fix them:

```go
k := 2
f := func(x int) int { return x * k }
var wg sync.WaitGroup
wg.Go(func() { fmt.Println(f(1)) })
wg.Go(func() { fmt.Println(f(2)) }) // error[move]: use of moved value: f
```

```go
var fib func(n int) int
fib = func(n int) int { // error[init]: use of possibly uninitialized fib
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2) // error[borrow]: cannot borrow fib as mutable more than once
}
```

```go
p := fmt.Println // error[unsupported]: fmt.Println can only be called directly
p("a", 1)
```

0004 makes every call of a closure an exclusive use ("calls may update
captured state"), so a closure cannot be called from two places at
once even when it only reads what it captured; a closure cannot refer
to itself; and the `fmt` printing functions are compiler built-ins with
no function value.

## Decisions

Taken in the 2026-11-21 planning session.

1. **Shared-callable closures (inferred, no new syntax).** A borrowing
   closure literal is *shared-callable* when its body
   * captures every variable **shared** (0004's rule: it never assigns,
     `mut`-borrows, `take`s from or exclusively calls it), and
   * calls only shared-callable closures, named functions and owning
     closures it does not capture.

   Calling a shared-callable closure is a **shared use** of the closure
   value: it can be called while other shared borrows of it exist,
   captured by several closures (each capture is a shared reborrow, not
   a move), and called from its own body (decision 2). The property
   belongs to the *value* the checker can see: it holds for a local
   variable initialized with such a literal (and not reassigned with a
   non-shared-callable value), not for `func` parameters, fields or
   results, which stay exclusive to call (0004). This is Rust's `Fn`
   versus `FnMut`, inferred.
2. **Scoped goroutines may share one.** A `wg.Go` literal that calls a
   captured shared-callable closure captures it by shared reborrow
   instead of moving it (0010's "moves each reference-typed variable"
   rule is narrowed), provided every variable the closure captures has a
   **Sync** type (0010). So the first example is accepted, and three
   goroutines may call one `doIncrement` that locks a mutex.
3. **Recursive closures.** In
   ```go
   var f func(P) R      // or *func(P) R
   f = func(p P) R { ... f(...) ... }   // or &func
   ```
   uses of `f` inside the literal assigned to `f` refer to **the closure
   itself**, not to a captured variable, when the assignment is the
   first assignment of `f` and `f` is never assigned again (otherwise
   Go would call whatever `f` holds at the time, and the program is
   rejected as today). The self-reference is not a capture: `f` is not
   read before it is initialized, and the closure does not borrow
   itself. A self-call is checked like a call to any function that
   takes the closure's captures with their capture modes: no loan of a
   mutably captured variable may be live across it ("cannot call f
   while total is borrowed"). An owning closure's self-call passes its
   own environment. Only the `var` form is covered: in
   `f := func...` Go does not bring `f` into scope inside the literal.
4. **`fmt` function values.** `fmt.Print`, `Println`, `Printf`,
   `Sprint`, `Sprintln`, `Sprintf`, `Errorf`, `Fprint`, `Fprintln`,
   `Fprintf` may be used as values (`p := fmt.Println`,
   `var p = fmt.Println`, passed as an argument, stored in an owning
   closure's environment). Their GBC types keep Go's shape with borrowed
   arguments: `func(a ...ref[any]) (int, error)`,
   `func(format ref[string], a ...ref[any]) (int, error)`,
   `func(a ...ref[any]) string`, …, `func(w mut[io.Writer], a
   ...ref[any]) (int, error)`. Named functions have no environment, so
   these values are Copy-free plain `func` values that are
   shared-callable and Sync.
5. **Borrowed `any` arguments.** A variadic `...ref[any]` parameter
   accepts any argument expression as a direct `fmt` call does: a
   variable or field is borrowed (`&x`), a constant or temporary is
   materialized for the duration of the call. This is the same rule
   0014 applies to direct `fmt` calls, extended to values of these
   types; it is not M32's general implicit borrow.
6. **Formatting behind a value.** Calls through a value format with the
   dynamic `any` printer (the code path `%v` of an interface value
   already uses, 0005); direct calls keep the static per-type fast
   path. Output must be identical; `TestStdDifferentialFmt` gains a
   value-call variant.
7. **Translator.** `gbc translate` maps Go's `fmt` function values to
   these values (adding `&` where its argument model needs it), turns a
   shared closure called from several goroutines into a shared-callable
   one when its captures allow (else keeps the diagnostic), and keeps
   recursive closures as they are.

## Accepted examples

Go (since M53):

```go
type Container struct {
	mu       sync.Mutex //gbc:guards counters
	counters map[string]int
}

func (c *Container) inc(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counters[name]++
}

func (c *Container) get(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counters[name]
}

func main() {
	k := 2
	f := func(x int) int { return x * k } // shared-callable
	g := func() int { return f(1) }
	h := func() int { return f(2) }
	fmt.Println(g(), h()) // both hold shared borrows of f

	c := Container{counters: map[string]int{}}
	inc := func(name string, n int) { // captures c shared; Container is Sync
		for range n {
			c.inc(name)
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { inc("a", 10000) })
	wg.Go(func() { inc("b", 10000) })
	wg.Wait()
	fmt.Println(c.get("a"), c.get("b"))

	var fib func(n int) int
	fib = func(n int) int {
		if n < 2 {
			return n
		}
		return fib(n-1) + fib(n-2)
	}
	fmt.Println(fib(7))

	name := "n"
	p := fmt.Println
	p("total:", 3, name)
}
```

`gbc run` prints `2 4`, `10000 10000`, `13` and `total: 3 n`. In the
inferred form (`gbc translate -emit-gbc`) `Container` holds `mu
mutex[ContainerMuGuarded]`, the closures are unchanged, and the alias
`p` of a named function is inlined (`fmt.Println("total:", 3, name)`,
decision 7). A `fmt` value passed to a parameter is GBC's form only
(the parameter type needs borrowed arguments), in the escape-hatch
dialect (a `//go:build gbc` file):

```go
//go:build gbc

logf := fmt.Printf
run(logf) // func run(log func(format ref[string], a ...ref[any]) (int, error))
```

## Rejected examples

Go (`gbc check`; each in its own program):

```go
total := 0
add := func(x int) { total += x } // captures total exclusively: not shared-callable
var wg sync.WaitGroup
wg.Go(func() { add(1) })
wg.Go(func() { add(2) })
// main.go:13:8: error[translate]: cannot translate: add is used after it was moved (at line 12); the value has one owner in GBC (add //gbc:clone above line 12 to copy it)

//gbc:shared
counts := map[string]int{} // rc[cell[map[string]int]]
read := func(k string) int { return len(counts) + len(k) } // shared-callable, but rc is not Sync
var wg sync.WaitGroup
wg.Go(func() { read("a") })
// main.go:13:8: error[translate]: cannot translate: wg.Go: the goroutine cannot call read, which captures counts (type rc[cell[map[string]int]]): rc handles are not thread-safe (their counts are not atomic); use arc[T]

var f func() int
f = func() int { return f() + 1 }
f = other
// main.go:10:2: error[translate]: cannot translate: f is assigned again: a recursive closure must be assigned once (Go would call whatever f holds at the time)

func apply(f func()) {
	var wg sync.WaitGroup
	wg.Go(func() { f() }) // a func parameter may hold any closure; see 0010, M43
	wg.Wait()
}
// main.go:7:8: error[translate]: cannot translate: wg.Go: the goroutine cannot call f (type func()): its captures are not known here, so they may not be safe to share between goroutines (only a local bound once to a function literal or a named function can be used)
```

The recursive closure holding a borrow across its self-call is 0004's
example (`cannot call walk while total is borrowed`).

## Ownership invariants

* A shared-callable closure never writes its captured variables, so
  concurrent or re-entrant calls only read; captures shared with other
  goroutines are Sync, so those reads are data-race free (the same
  argument as for shared `ref[T]` captures in 0010).
* The closure's loans are unchanged: shared borrows of its captures for
  its lifetime; every holder of a reborrow of it is bounded by them.
* A recursive closure's self-reference is resolved statically to the
  closure's own code and environment; no cycle of ownership is created
  (an owning closure does not own itself).
* `fmt` values are named functions: no environment, nothing to destroy.

## Compatibility impact

Only accepts programs rejected today. Existing diagnostics change in
three places: the `use of moved value` for a `func` captured by two
`wg.Go` literals becomes accepted or a Sync error; `possibly
uninitialized` for self-referencing closures; `can only be called
directly` for `fmt` values (kept for other built-ins). Fail fixtures
covering these are updated in the same commits.

## Tests

* Run fixtures: shared-callable closure captured by two closures and by
  three `wg.Go` goroutines (also under `make tsan`); recursive borrowing
  and owning closures (fib, a tree walk with a mutable capture);
  `fmt` values stored, passed, called with constants, variables and
  temporaries, `Fprintf` to a file.
* Fail fixtures: each rejected example above.
* `TestStdDifferentialFmt` value-call variant.
* Go by Example: `mutexes`, `recursion`, `string-functions` (and the
  `p := fmt.Println` aliases in `time`, `time-formatting-parsing`).

## Implementation notes

* Decisions 1-2 (M37 T4): `internal/ir/shared.go`, `CallValue.Shared`,
  the borrow checker's `checkSpawnEnvs`; see 0004 and 0010.
* Decision 3 (M37 T5): `types.CallSelf`, `ir.Call.Self`; see 0004.
* Decisions 4-6 (M37 T6): the values are prelude functions
  (`__gbc_fmtV_Println`, ...) that call `fmt` with a run-time format and
  a spread `view[ref[any]]` (accepted by `fmt` like `[]any`: same C
  representation). `...ref[I]` variadic parameters (`I` an interface)
  are allowed; other reference elements stay rejected (0019). The checker inserts `&` before each
  argument that is not a reference (`Info.ValueBorrows`), and constants
  and temporaries are materialized in statement temporaries
  (`Info.BorrowTemps`). The borrowed interface of such an argument uses
  a second descriptor for its type (`gbc_typev_dN`: same id, the direct
  formatter, Go's value type name), so it prints like the value;
  concrete type assertions and type switches compare descriptor ids
  instead of addresses so both descriptors match. 0014 lists the types.
* Decision 7 (M37 T7): `internal/translate/funcaliases.go` inlines
  aliases of named functions; shared-callable and recursive closures
  translate unchanged. A Go `fmt` value passed as an argument
  (`run(fmt.Printf)` with a `func(string, ...any)` parameter) is not
  translated: the parameter type would need borrowed arguments.

## Unresolved questions

* Naming shared-callable function types (`ref[func(...)]`) so a
  parameter can be called from several goroutines: deferred (the human
  chose inference only). Answered by M58: `func(sync, ...)`
  (0048 decision 3) names a shared-callable function type with Sync
  captures, so a parameter of that type can be called from several
  goroutines; Go input infers it for a parameter a `wg.Go` literal
  captures (or takes `//gbc:param f=sync`, 0048 decision 4).
* Function values of other built-ins (`len`, `append`, generic stdlib
  built-ins): not covered.
