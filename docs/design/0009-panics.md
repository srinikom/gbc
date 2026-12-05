# 0009 — Panics: unwinding and `recover`

Status: implemented (M11). Supersedes the abort-only rule of 0001 §5.
Builds on 0001 (cleanup), 0004 (deferred literals), 0005 (interfaces,
`error`). Changes from the accepted proposal are marked *(changed)*.

## Motivation

Until M11 every panic — `panic(v)` and runtime errors (index out of range,
nil dereference, division by zero, failed assertions, nil-map writes,
bad slice bounds) — printed a message and exited immediately: no deferred
call ran and no value was destroyed. That is sound but breaks:

* deterministic cleanup on error paths (a `Drop` that flushes or releases a
  resource never runs);
* Go's `defer` + `recover` idiom, which translated Go code (M14) relies on;
* Go's output order: Go runs deferred calls, then prints the panic.

## Semantics

* **Unwinding (default).** A panic unwinds the stack. In each function it
  runs the pending deferred calls (LIFO, as for a normal return), then
  destroys every live owned local and temporary, then continues in the
  caller. Destruction uses the same functions as normal scope exits.
* **`recover()`** returns the current panic value as an owned `any`, or
  `nil` when there is none. It may only be called directly in the body of
  a function literal used in a `defer` statement (`defer func() { ... }()`);
  elsewhere it is a compile error (Go returns `nil` there). After a
  recovery the function whose deferred call recovered returns normally:
  *(changed)* like Go, it returns the results a `return` statement set
  before the panic (a deferred call panicking after `return 7` still
  returns 7), and the **zero values** of its results otherwise (since
  M18, named results return their current values, 0020); therefore
  `recover` is rejected in functions whose result types have no zero value
  (references, types with `Drop`, borrowing structs). The remaining
  deferred calls of the function still run.
* **Panic values.** `panic(v)` takes ownership of `v` as an `any`:
  strings, numbers and booleans are boxed; owned interface values (e.g.
  `error`) move; a borrowed interface (`ref[I]`) is formatted into a
  string. Runtime errors are `error` values whose `Error()` text is Go's
  message (`runtime error: index out of range [5] with length 3`), so
  `r.(error)` works on them.
* **Unrecovered panics** reach `main` after every frame has been cleaned
  up; the program prints `panic: <value>` (an `error` prints its `Error()`)
  to stderr and exits with status 2. With the leak checker enabled the
  panic value is destroyed first and any leak exits with status 3, so tests
  verify that panic paths free everything.
* **Panics during cleanup.** A panic raised by a deferred call replaces the
  current panic and unwinding continues (Go semantics; the message chain
  `panic: first` / `\tpanic: second` is printed; recovering the second
  panic discards both, as in Go). *(changed)* A panic escaping a `Drop`
  method always aborts the process with `fatal error: panic during cleanup
  (a Drop method panicked)` — while unwinding (as proposed) and also on a
  normal scope exit: destructors must not panic. Letting a destructor
  panic unwind outside unwinding would require every destructor call to be
  a panic point, and a struct's remaining fields to be destroyed by a
  nested landing; aborting keeps destruction a straight-line operation.
* **`fmt` and panicking methods** *(added)*. As in Go, a panic in a
  `String` or `Error` method called by `fmt` is caught and printed in the
  output (`%!v(PANIC=String method: msg)`); it does not unwind.
* **Not recoverable:** stack overflow and out-of-memory abort.
* **`-panic=abort`** keeps the pre-M11 behaviour (print, exit 2, nothing
  runs) for smaller and slightly faster binaries. `recover` then always
  returns `nil`, and a panicking `String` method called by `fmt` exits too.
  The program is checked exactly as with unwinding, and the generated C is
  the same: the strategy is selected when the C is compiled
  (`-DGBC_PANIC_ABORT`).

## Ownership interaction

* Every point that may panic is an exit of its function for the borrow
  checker (an *unwind edge* to a landing block that runs the deferred calls
  and destroys locals). Consequences:
  * a deferred function literal may only capture variables that are
    initialized and not moved at every point after its `defer` statement
    that may panic — the same rule as for normal returns, applied to more
    exits;
  * borrows held by deferred calls stay live until unwinding ends.
* Owned storage is always either a live value or all-zero bits: moves zero
  their source, destruction zeroes the destroyed object, and locals start
  zeroed. A landing block can therefore destroy every owned local of the
  function: moved, destroyed or never-initialized ones are no-ops. This is
  what makes cleanup exact without per-point drop flags.
* Within one statement, all runtime checks of operands run before any value
  is moved, and a value computed for an assignment is destroyed if the
  destination's check fails, so a panic in the middle of a statement never
  leaks.

## Implementation

* IR: each block records its unwind target (`Block.Unwind`), a landing
  block per number of `defer` statements already passed; landing blocks run
  the deferred calls (guarded by their flags; since M20 a function with a
  `defer` in a loop drains a run-time list instead, 0022), destroy all owned locals
  except the result and end in `Resume`. Since M12, borrowing locals with
  a destructor (`sync.WaitGroup`) are destroyed first, so a WaitGroup
  waits for its goroutines before anything they borrow is destroyed
  (0010). `panic` is a terminator with an
  unwind edge. Deferred calls are bracketed by `DeferMark`s so codegen can
  save/restore the panic state around them. `ir.MayPanic` defines the
  panic points (runtime checks, calls, `panic`, the end of a deferred call
  run on a normal exit); the borrow checker and codegen share it.
* Borrow checker: the state flowing into a landing block is the union of
  the states before and after every panic point that unwinds to it
  (initialization, loans); at a panic point the locals live in the landing
  block are live. Landing blocks destroy every local, so their `Drop`s are
  not uses by themselves; instead a borrowing value with `Drop` is a use at
  each panic point where it may be initialized (a small forward analysis).
* Runtime (`gbc_rt.h`): the current panic is a value (`any`) or a runtime
  error message, plus the text of the panics it replaced; raising sets a
  flag and returns. Runtime checks (`GBC_IDX`, `GBC_NN`, division, shifts,
  slice bounds, assertions, nil maps, `make`) raise and jump to the landing
  block; the flag is tested after calls. A landing block sets the panic
  aside (`gbc_land_begin`) so deferred calls and destructors run normally,
  `recover` takes it from there, and `gbc_land_end` resumes unwinding
  unless it was recovered. `recover` turns a runtime error message into an
  `error` value through the prelude (`__gbc_runtimeErrorNew`). `main`
  tests the flag after `F_main` and calls `gbc_die`.
* No leaks on a failed check: when a statement moves owned values and may
  panic, its operands are first evaluated into temporaries, and a failing
  check destroys the ones moved so far before jumping; an assignment's
  value is destroyed if the destination's check fails; map inserts destroy
  the key and value on a nil map; `fmt` evaluates its operands before
  allocating its buffer (LeakSanitizer found that one).
* Cost: a whole-program fixpoint finds functions that can never panic
  (no runtime check, `panic`, indirect call or call to a function that
  may panic); calls to them need no flag test. Landing blocks with nothing
  to run return directly. On the benchmarks unwinding costs 0–8% over
  `-panic=abort` (`fib` compiles to identical code) and up to ~4 KB of
  binary size.

## Accepted example

Go (since M53; a destructor is a `Drop` method marked `//gbc:drop`,
0040):

```go
type Guard struct{ name string }

//gbc:drop
func (g *Guard) Drop() { fmt.Println("drop", g.name) }

func div(a, b int) int { return a / b }

func run() int {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	g := Guard{"g"} // Drop runs while unwinding
	_ = g
	return div(1, 0)
}
```

`run` prints `recovered: runtime error: integer divide by zero` (deferred
calls run first, as at a normal return), then `drop g`, and returns 0.

## Rejected examples

Go (`gbc check`; each in its own program). Go copies a string or
pointer where GBC moves it, so the moves are marked `//gbc:move` and the
parameters pinned `own` (0040):

```go
func g() {
	r := recover()
	fmt.Println(r)
}
// main.go:6:7: error[translate]: cannot translate: recover must be called directly in a function literal deferred with defer func() { ... }() (docs/design/0009-panics.md)

//gbc:param s=own
func h(s string) {
	defer func() { fmt.Println(s) }() // main.go:9:2: error[translate]: use of moved value: s (moved at line 11, //gbc:move)
	//gbc:move
	t := s // the value moves here, before the deferred function runs at function exit
	work(t)
}

//gbc:param b=own
func consume(b *int) { fmt.Println(*b) }

//gbc:param b=own
func k(b *int, xs []int) int {
	defer func() { fmt.Println(*b) }() // main.go:10:2: error[translate]: use of moved value: b (moved at line 12, //gbc:move)
	//gbc:move
	consume(b)   // consume may panic after b moved into it
	b = new(int) // reinitializing afterwards does not help
	return xs[3]
}
```

A recovering function whose result is a reference has no Go form (a
`*T` result is an owning pointer unless it borrows a parameter); in the
escape-hatch dialect (a `//go:build gbc` file):

```go
//go:build gbc

func f() ref[int] {
	defer func() { recover() }() // error: f's result type ref[int] has no zero value
	...
}
```

## Compatibility impact

* Go programs using `defer`/`recover` with unnamed results behave as in Go
  (a recovering function returns zero values). Named results — which Go
  code uses to return an error from a recovered panic — are supported
  since M18 (0020).
* `recover` outside a deferred literal is an error instead of returning
  `nil`.
* Assertions on recovered values work for strings/numbers (`r.(string)` is
  a `ref[string]`) and errors.
* Runtime errors are plain `error` values: `r.(runtime.Error)` is not
  available.
* `panic` takes strings, numbers, booleans and interface values (as
  before); other values must be put in an interface (`panic(&T{...})`).

## Testing

* Run fixtures: `recover.go` (marked `gocompat`: output identical to `go
  run`), `unwind.go` (destructor output on every kind of panic path, leak
  checked), `panic_unrecovered.go` (chained message, status 2, no leak),
  `panic_drop.go` (abort), `panic_abort.go` (`// panic: abort` header);
  the eight runtime-error fixtures from M3–M10 now unwind.
* Fail fixtures: `gbcsyntax/fail/recover_types.go`, `fail/unwind_borrow.go`.
* All run fixtures pass under ASan/UBSan/LSan; every compiling single-line
  deletion of the new fixtures produces valid C; fuzzing clean.

## Unresolved questions

* ~~Named results (needed for the full `err = recover()` idiom).~~ M18
  (0020).
* ~~Panics in concurrent code.~~ M12: per-thread panic state; an
  unrecovered goroutine panic ends the program (0010).
* Stack traces.
* Stack overflow is still a SIGSEGV, not a recoverable or reported panic.
