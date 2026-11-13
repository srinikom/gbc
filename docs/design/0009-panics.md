# 0009 — Panics: unwinding and `recover`

Status: accepted (M11). Supersedes the abort-only rule of 0001 §5. Builds
on 0001 (cleanup), 0004 (deferred literals), 0005 (interfaces, `error`).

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
  recovery the function whose deferred call recovered returns normally,
  with the **zero values** of its results; therefore `recover` is rejected
  in functions whose result types have no zero value (references, types
  with `Drop`, borrowing structs).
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
  `panic: first` / `panic: second` is printed). A panic raised by a `Drop`
  method while unwinding aborts the process immediately with
  `panic during cleanup` (destructors must not panic, as in Rust). Outside
  unwinding, a panicking `Drop` unwinds like any other panic.
* **Not recoverable:** stack overflow and out-of-memory abort.
* **`-panic=abort`** keeps the pre-M11 behaviour (print, exit 2, nothing
  runs) for smaller and slightly faster binaries. `recover` then always
  returns `nil`. The program is checked exactly as with unwinding.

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
  the deferred calls (guarded by their flags), destroy all owned locals and
  end in `Resume`. `panic` is a terminator with an unwind edge. Deferred
  calls are bracketed by markers so codegen can save/restore the panic
  state around them.
* Runtime: a panicking flag and the current panic (value or runtime-error
  message); raising sets them and returns; generated code checks the flag
  after calls that may panic and jumps to the landing block; runtime
  checks jump directly. A whole-program analysis finds functions that can
  never panic; calls to them need no check.
* `main` checks the flag after `F_main` returns.

## Accepted example

```go
func div(a, b int) int { return a / b }

func run() int {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	g := Guard{"g"} // Drop runs while unwinding
	return div(1, 0)
}
```

`run` prints `drop g`, then `recovered: runtime error: integer divide by
zero`, and returns 0.

## Rejected examples

```go
func f() ref[int] {
	defer func() { recover() }() // error: f's result type ref[int] has no zero value
	...
}

func g() { r := recover() } // error: recover must be called in a deferred function literal

func h(s string) {
	defer func() { fmt.Println(s) }()
	t := s       // error: s moved, but the deferred literal may run after a panic below
	work(t)
}
```

## Compatibility impact

* Go programs using `defer`/`recover` with unnamed results behave as in Go
  (a recovering function returns zero values). Named results — which Go
  code uses to return an error from a recovered panic — are still
  unsupported; the recovering function can store into a captured variable
  instead.
* `recover` outside a deferred literal is an error instead of returning
  `nil`.
* Assertions on recovered values work for strings/numbers (`r.(string)` is
  a `ref[string]`) and errors.

## Unresolved questions

* Named results (needed for the full `err = recover()` idiom).
* Panics in concurrent code (M12: per-thread panic state).
* Stack traces.
