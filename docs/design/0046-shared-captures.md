# 0046 — Captured variables shared between closures

Status: accepted (delegated by the human, 2026-12-05). Plan:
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
   `arc[mutex[T]]`: each statement that uses it locks it once
   (`_g := n.LockChecked()`, the statement with `n` replaced by `(*_g)`,
   `_g.Unlock()`); a use where no statement can hold the guard (a `for`
   condition or post statement, the right operand of `&&`/`||`) locks
   for that expression only. The lock is a class 2 difference (0040),
   listed by `-explain`: a statement that uses the variable and calls
   code that uses it again panics (`LockChecked`), and a statement that
   blocks while holding it blocks the other goroutines that use it.
   `//gbc:shared sync` means the same. On an integer or bool the
   directive is accepted and decision 1 applies (no lock, nothing
   listed). `//gbc:shared` on a map or slice keeps its meaning (0040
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
   * its address taken (`&n`): a pointer into the cell would outlive
     the lock or bypass the atomic;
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
	add := &func(x float64) { _g := _sum.LockChecked(); (*_g) += x; _g.Unlock() }
```

## Rejected examples

```go
x := 0.5
fs := []func(){func() { x *= 2 }}
fs[0]()
fmt.Println(x)
// error[translate]: cannot translate: x is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 4): Go shares the variable, GBC would give the literal its own copy; mark it //gbc:shared to share it, ...

n := 0
f := func() { n++ }
go f2(f)
p := &n // error: n is shared with a closure (it becomes arc[atomic.Int64]): its address cannot be taken

//gbc:shared
total := 0.0
add := func(x float64) { total += x }
fs := []func(float64){add}
total = total + apply(fs[0]) // compiles; panics at run time if apply calls fs[0] (relock), a listed divergence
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
