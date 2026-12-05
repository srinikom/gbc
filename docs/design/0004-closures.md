# 0004 — Closures and function values

Status: accepted (M7). Builds on 0001 (ownership) and 0003 (views).

## Motivation

A Go closure keeps the variables it mentions alive through the garbage
collector. Without a GC a closure must either **borrow** its captured
variables, so the borrow checker bounds how long it lives, or **own** them,
so they move into a heap environment the closure destroys. Most Go code uses
the first kind (callbacks: comparators, visitors, `defer func(){...}()`); the
second covers generators, stored handlers and returned closures.

## Types

| Type | Written | Meaning | Copy | Drop | Zero value |
|---|---|---|---|---|---|
| `func(P...) R` | `func(...) {...}`, a named function | **borrowing** callable; may capture variables by reference | no (moves; reborrowed implicitly when passed) | no | none |
| `*func(P...) R` | `&func(...) {...}`, a named function | **owning** closure; captured values live in a heap environment | no (moves) | yes: destroys captures, frees the environment | `nil` |

* `func(...)` is a **reference type** (like `ref`, `mut`, views): it may be
  a local, a parameter or a single result, never a struct field, element,
  or box content. It never owns anything.
* `*func(...)` is an ordinary owned value: it may be stored anywhere,
  returned, and moved; it is compared only with `nil`.
* Function types may not return references (`ref`, `mut`, views, `func`):
  a call result's provenance would have to name captured state. Planned with
  lifetime annotations (M10). Since M10 they may, with elided lifetimes
  (0008-lifetimes.md).
* Named (top-level) functions are values of either type; they have no
  environment.
* `*func(...)` values coerce to `func(...)` (a borrow of the owning closure).

## Borrowing closures (`func(...) {...}`)

Each captured variable is **borrowed when the closure is created**:

* **exclusively** if the body assigns to it (also `x++`, `x.f = …`,
  `x[i] = …`, `x = append(x, …)`), borrows it with `mut(...)`/`mut(x[a:b])`,
  calls a `mut` method on it, `take`s from it, or calls it (for captured
  closures);
* **shared** otherwise.

The closure value holds these loans, so the NLL rules apply: while the
closure may still be called, conflicting uses of the captured variables are
errors; after its last use they are free again. Go semantics are preserved:
the closure sees and updates the variables themselves, not copies.

Captured variables cannot be moved out of inside the body (that would make
the closure callable only once); the diagnostic suggests an owning closure.
Capturing a reference-typed variable (a `ref`, view or borrowing closure)
also inherits that variable's loans.

Calling a closure is an exclusive use of the closure value (calls may update
captured state), so a closure cannot be called through a shared reference
or view, and cannot be passed as an argument to its own call. Passing a
`func` value as an argument reborrows it implicitly, so the caller keeps it.

**Shared-callable closures (M37, 0032).** A local variable bound to a
borrowing closure literal, and never assigned again, whose literal
captures every variable shared (it never assigns, `mut`-borrows, `take`s
or exclusively calls a captured variable) is *shared-callable*: calling
it is a shared use (a read) of the variable, like Rust's `Fn`. Closures
that call it capture it shared, so several closures (and `wg.Go`
goroutines, 0010) may hold it at once:

```go
k := 2
f := func(x int) int { return x * k }   // shared-callable
g := func() int { return f(1) }         // captures f shared
h := func() int { return f(2) + g() }
fmt.Println(g(), h(), f(3))
```

The property is inferred per variable; `func` parameters, fields and
results stay exclusive to call (there is no type for shared-callable
values). A closure that calls a captured closure that is not
shared-callable captures it exclusively and is not shared-callable
itself. A reference result of a shared call borrows the closure shared.

**Recursive closures (M37, 0032 decision 3).** In

```go
var fib func(n int) int
fib = func(n int) int {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}
```

(or, in the escape-hatch dialect, `var f *func(...)` with `f = &func...`), calls of `fib` directly in the
literal's body call the closure itself: they are not a capture of `fib`, so
`fib` is not read before it is initialized and the closure does not borrow
itself. This applies when `fib` is declared with `var` and no value and is
assigned once ("f is assigned again: a recursive closure must be assigned
once", since Go would call whatever `f` holds at the time). A self-call
uses the closure's captured variables as the closure does, exclusively if
it captures them mutably, so no conflicting loan may be live across it:

```go
walk = func(n int) {
	r := &total
	walk(n - 1) // main.go:13:3: error[translate]: cannot translate: cannot call walk while total is borrowed (walk captures it mutably)
	*r++
}
```

An owning closure's self-call works on its own environment in place. Not
supported yet: using `f` as a value or from a nested literal inside its
own body, `go`/`defer` of a self-call, and self-calls of closures that
return references. As in Go, `f := func...` does not bring `f` into
scope inside the literal.

## Owning closures (`&func(...) {...}`)

Captured variables are **moved** into a heap environment when the closure is
created (Copy-type values are copied), exactly like passing them as
arguments; later uses of moved variables are "use of moved value" errors.
The body works on the environment's copies, which persist across calls (a
counter generator keeps its count). **This diverges from Go**: the enclosing
function no longer sees updates made by the closure.

Owning closures cannot capture reference-typed variables (`ref`, `mut`,
views, `func`): the closure may outlive the borrowed data.

Destroying an owning closure destroys its captured values (in capture order)
and frees the environment; a `nil` closure is a no-op. Calling a `nil`
owning closure panics with a nil-dereference error.

## Deferred function literals

`defer func(params) {...}(args)`:

* `args` are evaluated when the `defer` statement executes (as in Go);
* the closure itself is created **at function exit**, immediately before it
  is called, so it borrows its captured variables only for the duration of
  the call and sees their values at exit (Go semantics). Deferred calls run
  before locals are destroyed (0001 §5), so every captured variable is
  still alive.

`defer` of other closure values and `defer` inside loops are supported since
M20 (0022-defer-loops.md).

## Examples

Since M53 user code is Go: a closure is written `func(...) {...}`, and
the translator infers an owning closure (`&func`, type `*func(...)`)
where the value escapes: it is returned, stored in a field or element,
or started with `go`. `&func` and `*func` are written by hand only in the
escape-hatch dialect (a `//go:build gbc` file, 0040 decision 5).

Accepted (Go):

```go
func apply(v []int, f func(int) int) {
	for i := range v {
		v[i] = f(v[i])
	}
}

func counter() func() int {
	n := 0
	return func() int { n++; return n } // escapes: an owning closure
}

func main() {
	k := 3
	s := []int{1, 2, 3}
	apply(s, func(x int) int { return x * k }) // borrows k
	total := 0
	add := func(x int) { total += x } // borrows total mutably
	add(1)
	add(2)
	fmt.Println(total) // ok: add is dead
	next := counter()
	next()
	fmt.Println(next())                           // 2
	defer func() { fmt.Println("exit", total) }() // sees the final total
	total = 100
}
```

`gbc run` prints `3`, `2` and `exit 100`. `gbc translate -emit-gbc`
prints the inferred form:

```go
func apply(v mutview[int], f func(int) int) { ... }

func counter() *func() int {
	n := 0
	return &func() int { n++; return n }
}

func main() {
	...
	apply(mut(s[:]), func(x int) int { return x * k })
	...
}
```

Rejected (Go; `gbc check` output, each in its own `main`):

```go
total := 0
add := func(x int) { total += x }
total = 5
add(1)
// main.go:8:10: error[translate]: cannot translate: cannot assign to total because it is borrowed; a view or borrow of total is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)

var f func()
{
	x := 1
	f = func() { fmt.Println(x) }
}
f()
// main.go:9:7: error[translate]: cannot translate: x does not live long enough

type H struct{ cb func() } // a stored closure owns its captures

s := []string{"a"}
h := H{func() { fmt.Println(s) }} // s moves into the closure
h.cb()
fmt.Println(s)
// main.go:11:2: error[translate]: cannot translate: s is used after it was moved (at line 9); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 9 to copy here, which changes behavior if a copy is modified)
```

In the escape-hatch dialect the closure kinds are written by hand, and
two more rules show (Go input stores a `func` field as an owning
closure, and lowers `return name` in a closure without a move):

```go
//go:build gbc

type H struct{ cb func() }
// error[unsupported]: reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in a struct field unless the struct declares lifetime parameters (type S[a lifetime] struct{ f ref[T, a] })

s := []string{"a"}
g := &func() { fmt.Println(s) } // s moved into the closure
fmt.Println(s)                  // error[move]: use of moved value: s

name := "x"
h := func() string { return name }
// error[move]: cannot move captured variable name out of a borrowing closure (it may be called again); use clone(name)
```

(`gbc check -lang=gbc`.)

(The dialect and the constructs Go input cannot state, such as owning
closures inference does not see escape: docs/limitations.md, "Go input
cannot state these GBC constructs".)

## Ownership invariants

* A borrowing closure's environment holds only pointers to the captured
  variables; its storage is part of the creating function's frame and is
  never freed separately. The loans it holds keep every captured variable
  alive and correctly aliased for as long as the closure can be called.
* An owning closure's environment is owned by exactly one `*func` value and
  destroyed exactly once (moves zero the source, as for boxes).
* No reference into a closure environment ever escapes a call: closures
  cannot return references. (Since M10 they can; the result then borrows
  from the closure, 0008-lifetimes.md.)

## Representation

`{fn, env, drop}`: a code pointer to a trampoline taking the environment as
its first argument, the environment pointer (stack for borrowing closures,
heap for owning ones, `NULL` for named functions), and the environment
destructor (owning closures only). Since M38, a borrowing literal returned
by its function (an iterator, 0034 decision 1) has a heap environment
holding copies of its Copy captures (references included); the func value
owns it (`drop` set) and is released where its storage ends, while
reborrows carry no destructor. Closure bodies are lowered to ordinary
functions taking each captured variable as a `ref`/`mut` parameter, so the
borrow checker checks them like any other function.

## Compatibility impact

Callback-style Go code works unchanged when the callback parameter is
written `func(...)`. Stored closures must be written `&func` with
`*func(...)` types, and see copies of captured values. A borrowing
closure may be returned directly (`return func(...) {...}`, M38, 0034)
when it captures only Copy values and references: it borrows what its
function borrows. Recursive
closures (`var f func(); f = func() { f() }`) are rejected (the closure would
borrow itself); use a named function. Method values (`x.M`, `&x.M`) are
closures over the receiver; see 0006-method-values.md.

## Unresolved questions

* Read-only callables as a type (`ref[func(...)]`) so parameters can be
  shared-callable; since M37 only local variables are (0032). Since M58
  the thread-safe `func(sync, ...)` is such a type (shared-callable and
  Sync, 0048); a shared-callable type that is not Sync is not provided.
* Owning closures that capture by reference within a scope (useful with
  scoped goroutines, M12).
