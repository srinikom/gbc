# 0046 — Captured variables shared between closures

Status: implemented (M56, 2026-12-05; accepted under the human's
delegation the same day). Plan:
M56-shared-captures. Builds on 0004 (closures), 0010 (goroutines), 0011
(atomics, mutexes, Send/Sync), 0012 (rc/arc), 0016 (atomic globals),
0034 (returned iterators), 0040 (Go-source mode, `//gbc:shared` on a
variable).

## Motivation

An escaping function literal (returned, stored, appended, sent) becomes
an owning closure, and a goroutine's literal outside the `wg.Go` form
takes what it uses. Both get their own copy of a captured Copy variable,
where Go shares the variable. Since df3736b and 338581a the translator
rejects such programs (`internal/translate/capturecopy.go`) instead of
printing other values:

```go
func counter() (func(), func() int) {
	n := 0
	inc := func() { n++ }
	get := func() int { return n }
	return inc, get // Go: inc(); get() == 1
}
```

Nothing lets Go source express the sharing: `//gbc:shared` on a variable
takes only maps and slices, and those become `rc[cell[...]]`, which an
owning closure cannot capture (an owning closure may run on another
goroutine, so it must be Send; `rc` is not). Tests in the ecosystem
corpus hit it (`cenkalti/backoff/v4`, `spf13/pflag`: a closure counts
calls, the test reads the count afterwards).

## Facts checked (2026-12-05)

* `arc(x)` of a typed atomic (`atomic.Int64`, ...) or of `mutex(x)` is
  Send and Sync; `clone` of an `arc` handle is a new owner; methods
  reach the atomic or mutex through the handle (`n.Add(1)`,
  `n.LockChecked()`). An owning closure, a goroutine literal and a
  `wg.Go` literal accept such handles; an owning closure rejects an
  `rc` handle (`error[send]`).
* A returned iterator (0034 decision 1) copies Copy captures into a heap
  environment and cannot capture an owned handle ("cannot return a
  reference to local variable").
* Package-level integer and bool variables written after initialization
  already become typed atomics (`internal/translate/globals.go`):
  `x++` is `x.Add(1)`, reads are `int(x.Load())`.

## Decisions

1. **Integers and bools are inferred, as atomics.** A local variable
   declared with `:=` or `var` (one variable per statement) whose type
   is `int`, `int64`, `int32`, `uint`, `uint64`, `uint32` or `bool`
   (the types atomic globals use) and that the capture-copy rule would
   reject becomes `arc[atomic.T]` (`atomic.Int64` for `int`, ...):
   reads are `n.Load()` (converted back for `int` and `uint`), `n++`,
   `n--`, `n += e`, `n -= e` are `n.Add(...)`, `n = e` is
   `n.Store(...)`, other `op=` forms are `n.Store(n.Load() op e)`. No
   directive is needed and `-explain` lists nothing: a program that is
   free of data races behaves as in Go, and racing accesses each observe
   some write, as Go's memory model allows for word-sized values.
   No warning either (it is not a `-clone`/`-rc` rewrite): `gbc
   translate -emit-gbc` shows the inferred form.
2. **Each copying literal gets its own handle.** Every function literal
   that copies its captures (an owning closure, a goroutine literal
   outside `wg.Go`) and uses the variable gets a clone of the handle,
   declared just before the statement that creates the literal
   (`_n := clone(n)`), and its uses refer to the clone. A literal nested
   in another copying literal clones the outer literal's handle. A
   borrowing literal (a call argument, `defer`, `wg.Go`) borrows the
   function's handle. In a loop, each iteration's closure clones the one
   handle, so all of them share the variable declared outside the loop,
   as in Go; a variable declared inside the loop body is a new variable
   (and handle) per iteration, as in Go.
3. **Other Copy types need `//gbc:shared`.** For a float, complex,
   array or struct of Copy fields, a small integer (`int8`, `uint16`,
   ...) or a named type, the rejection stays and names the directive.
   `//gbc:shared` on the variable's declaration makes it
   `arc[mutex[T]]`: a statement that changes it locks it once
   (`_g_x := x.LockChecked()`, the statement with `x` replaced by
   `(*_g_x)`, `_g_x.Unlock()`); every other use reads a copy under the
   lock through a generated helper (`_shared_T(&x)`), so a statement
   that only reads holds nothing. A change where no statement can hold
   the guard (a `for` post statement, an `if` or `switch` init) locks
   for that one use; a change in a condition, tag or range clause is
   rejected. The lock is a class 2 difference (0040), listed by
   `-explain`: a statement that changes the variable and calls code
   that uses it again panics (`LockChecked`), and a statement that
   blocks while holding it blocks the other goroutines that use it.
   (Implementation, 2026-12-05: `//gbc:shared sync` stays a type
   directive, an error on a variable as before; on an integer or bool
   the directive changes nothing, since decision 1 already shares it,
   and the stale-directive check reports it.) `//gbc:shared` on a map
   or slice keeps its meaning (0040
   P5: `rc[cell[...]]` shared by `y := x` aliases); such a variable
   captured by a copying literal is out of scope here (it moves, as
   today).
4. **Goroutines.** Both lowerings are Sync: an atomic is accessed only
   through atomic operations, a mutex-held value only under the lock,
   so a goroutine, an owning closure run on another goroutine and
   `wg.Go` literals may all share the variable without a data race. The
   GBC checker verifies Send and Sync on the generated program; the
   translator does not ask it to trust anything.
5. **What is still rejected**, with the variable named:
   * its address taken (`&n`, also of a field or array element of a
     locked variable), or a locked array sliced: a pointer into the
     cell would outlive the lock or bypass the atomic;
   * an assignment of several values that includes it (`n, err = f()`),
     an assignment to it in a `range` clause or a `select` case;
   * a parameter, result, `range` or type-switch variable, or a
     variable declared together with others (`a, n := 1, 2`): declare a
     local of its own;
   * a capture by a returned iterator (0034 keeps Copy captures in the
     iterator's environment; a handle is not Copy);
   * other non-Copy captures: unchanged (they move into the closure;
     a later use is "use of moved value").
6. **Parallel subtests** (`t.Run` with `t.Parallel()`, M52 T6,
   `parallel.go`) keep their own capture check; sharing a counter with
   parallel subtests is a follow-up (out of scope).
7. **The `guard[...]` clone bug** (a `//gbc:shared sync` struct pointer
   captured by two closures, one stored: "cannot clone value of type
   guard[Counter]") is fixed in this milestone if its cause is in the
   translator; otherwise it is recorded in `docs/limitations.md`.
   (Implementation, T3: the cause was the translator. The owning
   closure moved the handle, and the repair of the later use cloned the
   guard the closure's statement had locked. Now each owning closure
   that captures a `//gbc:shared sync` pointer the function uses again
   gets a handle of its own, as in decision 2: `_c := clone(c)` before
   the statement, guards named after `_c`; `synccaptures.go`.)

## Accepted examples

```go
func counter() (func(), func() int) {
	n := 0
	inc := func() { n++ }
	get := func() int { return n }
	return inc, get
}

func main() {
	inc, get := counter()
	inc()
	inc()
	fmt.Println(get()) // 2

	calls := 0
	var fs []func()
	for i := 0; i < 3; i++ {
		fs = append(fs, func() { calls += i })
	}
	for _, f := range fs {
		f()
	}
	fmt.Println(calls) // 3

	done := false
	ch := make(chan bool)
	go func() { done = true; ch <- true }()
	<-ch
	fmt.Println(done) // true

	//gbc:shared
	sum := 0.0
	add := func(x float64) { sum += x }
	hs := map[string]func(float64){"add": add}
	hs["add"](1.5)
	fmt.Println(sum) // 1.5
}
```

`gbc translate -emit-gbc` gives (in part):

```go
func counter() (*func(), *func() int) {
	n := arc(_new_atomic_Int64(int64(int(0))))
	_n := clone(n)
	inc := &func() { _n.Add(1) }
	_n2 := clone(n)
	get := &func() int { return int(_n2.Load()) }
	return inc, get
}
...
	sum := arc(mutex(float64(0.0)))
	_sum := clone(sum)
	add := &func(x float64) { _g_sum := _sum.LockChecked(); (*_g_sum) += x; _g_sum.Unlock() }
	...
	fmt.Println(_shared_float64(&sum)) // a copy read under the lock
```

## Rejected examples

```go
x := 0.5
fs := []func(){func() { x *= 2 }}
fs[0]()
fmt.Println(x)
// error[translate]: cannot translate: x is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 4): Go shares the variable, GBC would give the literal its own copy; mark the variable //gbc:shared to share it (a statement that changes it then locks it), ...

n := 0
fs := []func(){func() { n++ }}
fs[0]()
p := &n
// error[translate]: cannot translate: n is captured by a function literal that outlives its statement and changed while other code uses it; GBC shares it as arc[atomic.Int64], but its address is taken here (a pointer would bypass the atomic): pass or store the value instead

//gbc:shared
total := 0.0
add := func(x float64) { total += x }
fs := []func(float64){add}
total = total + apply(fs[0]) // compiles; panics at run time if apply calls fs[0] (relock), a listed divergence

//gbc:shared
p := point{}
fs := []func(){func() { p.x++ }}
for p.grow() { // grow has a pointer receiver
}
// error[translate]: cannot translate: p is shared (//gbc:shared, arc[mutex[point]]) and changed in a condition, tag or range clause here: change it in a statement of its own
```

## Ownership invariants

* The variable's storage is one heap object owned by reference counts
  (`arc`): the function's handle and one handle per copying literal.
  It is freed when the last owner is destroyed, so no closure outlives
  it and nothing frees it while a closure can still run.
* No reference into the object outlives a statement: atomic loads
  return copies; a mutex guard is released at the end of the statement
  that took it (or the expression, decision 3) and cannot be stored.
* Interior mutation goes only through atomic operations or the mutex,
  so concurrent access is race-free; the handle types are Send and Sync
  and the GBC checker verifies it for owning closures, goroutines and
  `wg.Go`.
* No borrow-checker rule changes: the translator emits GBC the checker
  already accepts (shared borrows of a handle, moves of clones).

## Compatibility impact

Only accepts programs rejected since df3736b/338581a. The capture-copy
diagnostic stays for the types decision 3 covers, with the directive
named; integer and bool cases compile. Translation output changes only
for programs that were rejected.

## Unresolved questions

* Maps and slices (`//gbc:shared`, P5) captured by owning closures: they
  would need `arc[mutex[...]]` instead of `rc[cell[...]]`; not covered.
* Strings and other non-Copy captured variables written by a closure
  and used afterwards: they move today ("use of moved value"); a shared
  lowering would need clones on every read.
* Sharing with parallel subtests (decision 6).

## Implementation notes (M56)

* T1 (`internal/translate/sharedcaptures.go`): `planCaptureCopies`
  (capturecopy.go) collects its rejections per variable; integer and
  bool locals become atomics through `genAtomicUse` (shared with atomic
  globals, `globals.go`), each copying literal gets `_n := clone(...)`
  at its hoist point (nested literals clone the enclosing handle). The
  capture-copy rule now also treats an enclosing function literal like
  a loop: a closure created inside a literal that may run twice is
  another user of the variable (Go 22 23 where GBC would have printed
  12 21 without this).
* T2 (`sharedlocked.go`): statements that change a locked variable
  hold one `LockChecked` guard per handle; reads call
  `_shared_T(&h)`, a generated helper returning a copy. `-explain`
  lists only the locked form (`diverge.go`).
* T3 (`synccaptures.go`): see decision 7.
* Fixtures: `testdata/run/shared_capture_atomic.go`,
  `shared_capture_locked.go`, `shared_sync_captured.go` (gocompat,
  tsan); `testdata/translate/shared_captures.go`, `shared_locked.go`;
  `testdata/translate/fail/capture_copy.go`, `shared_capture_uses.go`,
  `shared_capture_locked.go`.
* Ecosystem (2026-12-05, `TestEcosystem` on the two modules): the tests
  of `cenkalti/backoff/v4` and `spf13/pflag` no longer stop at a
  captured counter; they now stop at `errors.As` and a package variable
  written after init (`tests:blocked:errors-as`,
  `tests:blocked:global-mutation`). The manifest is updated by the next
  corpus run.
