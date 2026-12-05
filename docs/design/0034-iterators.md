# 0034 — Range-over-func iterators

Status: implemented (M38, 2026-11-21). Builds on 0004 (closures), 0008 (lifetimes),
0018 (labels), 0022 (defer), 0023 (generics).

## Motivation

Go 1.23 lets `for x := range f` call a function `f(yield)` that pushes
values into the loop body, and the standard library returns such
iterators (`slices.All`, `maps.Keys`, `strings.SplitSeq`, user
collections). Go by Example's range-over-iterators:

```go
func (lst *List[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for e := lst.head; e != nil; e = e.next {
			if !yield(e.val) {
				return
			}
		}
	}
}

for e := range lst.All() {
	fmt.Println(e)
}
```

GBC has no `iter` package and no range over functions. The pattern fits
GBC's borrowing closures well: the yield function is the loop body,
lent to the iterator only for the duration of the call.

## Decisions

Taken in the 2026-11-21 planning session (iterators in M38, own design).

1. **Package `iter`.** `type Seq[V any] func(yield func(V) bool)` and
   `type Seq2[K, V any] func(yield func(K, V) bool)`. Both are
   **borrowing** function types (0004): an iterator may capture
   variables by reference, e.g. the collection it walks. A function may
   return one; its lifetime is elided as for any reference result (0008:
   tied to the borrowed parameters / receiver). An owning form is
   `*func(yield func(V) bool)` (stored iterators, generators).
2. **Element passing.** `V` is whatever the iterator yields. Collections
   lend elements as `iter.Seq[ref[T]]` (or `mut[T]` for in-place
   iteration); Copy element types may yield values. The yield
   parameter's borrow lasts for one call of the body. The translator
   maps Go's `iter.Seq[T]` to `iter.Seq[ref[T]]` when `T` is not Copy.
3. **Range over functions.** `for x := range seq`, `for k, v := range
   seq2` and `for range seq0` (a `func(yield func() bool)`) are
   accepted. The loop body becomes a borrowing closure `func(x V) bool`
   (capturing by 0004's rules, so the body may read and write enclosing
   variables, and the borrow checker rejects writes to the collection
   the iterator borrows). Lowering, as in Go:
   * `continue` → `return true`; falling off the body → `return true`;
   * `break` → set a done flag, `return false`;
   * `return v` from the enclosing function, labeled `break`/`continue`
     of outer loops (0018) and `goto` out of the body → record the exit
     and results, `return false`, then perform the exit after `seq`
     returns;
   * a `panic` in the body unwinds through the iterator.
4. **Iteration protocol checks.** Calling `yield` again after it returned
   `false`, or after the loop has exited, panics with Go's message
   ("range function continued iteration after function for loop body
   returned false"). A `yield` call after the iterator returned is
   impossible statically: `yield` is a borrowing `func` parameter, so the
   iterator cannot store it or hand it to a goroutine (0004, 0010).
5. **`defer` in the body** attaches to the enclosing function, as in Go
   (lowered with 0022's deferred-call list of the enclosing frame).
6. **Library iterators** (this milestone): `slices.All`, `Values`,
   `Backward`, `Collect`, `Sorted`; `maps.Keys`, `Values`, `All`,
   `Collect` (M41 adds the rest of `maps`); `strings.SplitSeq`,
   `FieldsSeq`, `Lines`. Element types follow decision 2.
7. **Out of scope:** `iter.Pull` (needs coroutine-style suspension; a
   later milestone could build it on goroutine stacks).

## Accepted examples

Go (since M53). A Go iterator yields copies, which the translator keeps
as exact clones (implementation notes below):

```go
type List struct{ items []string }

func (lst *List) Push(v string) { lst.items = append(lst.items, v) }

func (lst *List) All() iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, v := range lst.items {
			if !yield(v) {
				return
			}
		}
	}
}

func genFib() iter.Seq[int] {
	return func(yield func(int) bool) {
		a, b := 1, 1
		for {
			if !yield(a) {
				return
			}
			a, b = b, a+b
		}
	}
}

func main() {
	var lst List
	lst.Push("a")
	lst.Push("bc")
	total := 0
	for v := range lst.All() {
		total += len(v) // the body may write enclosing variables
	}
	fmt.Println(total) // 3
	for n := range genFib() {
		if n >= 10 {
			break
		}
		fmt.Println(n) // 1 1 2 3 5 8
	}
	m := map[string]int{"b": 2, "a": 1}
	keys := slices.Sorted(maps.Keys(m))
	fmt.Println(keys) // [a b]
}
```

`gbc translate -emit-gbc` prints the inferred form:

```go
func (lst ref[List]) All() iter.Seq[string] {
	return func(yield func(string) bool) {
		for _i := range lst.items {
			v := clone(lst.items[_i])
			if !yield(v) {
				return
			}
		}
	}
}
...
	keys := slices.Sorted(maps.Keys(&m))
```

An iterator that lends its elements (`iter.Seq[ref[T]]`, decision 2)
has no Go form: Go input cannot give a function type borrowed
parameters (docs/limitations.md, "Go input cannot state these GBC
constructs"). It is written in the escape-hatch dialect (a `//go:build
gbc` file):

```go
//go:build gbc

type List[T any] struct{ head *element[T] }
type element[T any] struct {
	next *element[T]
	val  T
}

func (lst ref[List[T]]) All() iter.Seq[ref[T]] {
	return func(yield func(ref[T]) bool) {
		for e := &lst.head; *e != nil; e = &(*e).next {
			if !yield(&(*e).val) {
				return
			}
		}
	}
}

total := 0
for v := range lst.All() {
	total += *v
}
```

## Rejected examples

Go (`gbc check`; each in its own program, `List` as above):

```go
var lst List
lst.Push("a")
for v := range lst.All() { // reported at the range statement, where the body's closure is created
	lst.Push(v)
}
// main.go:25:2: error[translate]: cannot translate: cannot borrow lst as mutable because it is also borrowed as shared; a view or borrow of lst is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)

saved := func(int) bool { return true }
seq := func(yield func(int) bool) { saved = yield }
// main.go:7:46: error[translate]: cannot translate: cannot store a value borrowing from parameter yield behind captured variable saved: its type does not allow that lifetime
```

Returning an iterator over an owned parameter is rejected only in the
escape-hatch dialect; Go input borrows the parameter instead (`func
each(xs []int) iter.Seq[int]` lowers to `func each(xs view[int])
iter.Seq[int]`):

```go
//go:build gbc

func leak(xs []int) iter.Seq[int] {
	return func(yield func(int) bool) { ... xs ... } // error[lifetime]: cannot return a reference to xs: parameter xs is owned by this function and destroyed when it returns
}
```

## Ownership invariants

* The loop body closure and every reference it yields live only for the
  `seq` call; nothing can retain `yield` (borrowing `func` values are not
  storable or Send).
* An iterator returned from a function borrows what it captures; the
  loop holds that borrow for the whole loop.
* Early exits run the iterator's own cleanup (its frame unwinds normally
  after `yield` returns `false`), then the body's deferred exit.

## Compatibility impact

New syntax only in the sense that `range` accepts function operands; no
accepted program changes meaning.

## Tests

Run fixtures (`// gocompat` where Go-shaped): every lowering of decision
3 (break, continue, return with owned results, labeled break/continue,
goto, panic through an iterator, defer in the body), Seq/Seq2/Seq0,
owning iterators, nested range-over-func, the library iterators; fail
fixtures: rejected examples, yield after false (run-time panic
fixture). Go by Example range-over-iterators. `make sanitize`.

## Implementation notes (M38 T4)

* **`iter`** is a built-in package (`internal/types/iter.go`): `Seq[V]`
  and `Seq2[K, V]` are generic *aliases* of the borrowing function types,
  so `ref[T]` type arguments are allowed (they only reach parameter
  position) and a literal is an iterator without conversion. `%T` of an
  iterator prints the function type, not `iter.Seq[...]`. `iter.Pull`
  is rejected.
* **Returned iterators.** A borrowing literal returned directly by its
  function (`return func(yield ...) {...}`) gets a heap environment
  (`MakeClosure.Escape`, the wg.Go path of 0010): Copy captures
  (references, views, numbers; also ones the literal modifies, which
  nothing else can observe after the function returns) are copied in,
  `mut`/`func` captures it does not assign are moved in, and any other
  capture stays a borrow, so the borrow checker rejects returning it.
  The func value owns the block (`gbc_fnval.drop`): moves clear their
  source, a reborrow (`FnBorrow`) carries no destructor, and a func local
  releases it where its storage ends (`StorageDead`, `FnRelease` in
  landing blocks). The release frees memory only, so it is not a use for
  the borrow checker. A literal returned through a variable
  (`it := func...; return it`) is still rejected.
* **The loop** is rewritten by the checker (`internal/types/rangefunc.go`)
  into a call of the iterator with the body as a borrowing closure,
  followed by the exits the body recorded, as Go's compiler does: a state
  variable (0 ready, 2 the body returned false, 3 the loop exited) checked
  at the start of the body gives decision 4's panics; `break`, `return`,
  labeled `break`/`continue` and `goto` out of the body set an exit code
  and return false. Generated declarations use synthetic type
  identifiers resolved by the checker. A nested range-over-func loop is
  rewritten when the outer body is checked, so the outer loop's exits
  seen from the inner body are plain returns there.
* **Results of a return in the body** that are variables of the
  enclosing function are read after the loop exits (so `return out`
  moves `out`); other results are evaluated in the body into temporaries,
  which need a zero value (a computed `Res` with `Drop` is rejected).
* **defer in the body** (decision 5) records each argument value in a
  slice declared at the function's top level (`Info.FuncPrologue`) and
  the statement's tag in a tag list; a deferred literal registered where
  the outermost such loop starts replays the calls in reverse order at
  function exit, so they interleave with the function's other deferred
  calls as in Go. Operands of `fmt` calls are cloned (fmt only borrows
  them); arguments must be owned types with zero values. The deferred
  function itself (a literal, or a method's receiver) is evaluated when
  it runs and cannot use the body's variables; `f(xs...)` is rejected.
  If the loop is itself inside a loop, the calls recorded by several
  executions run when the latest wrapper runs (Go would interleave them
  with deferred calls registered between the executions).
* **Library iterators** (T5, decision 6): see 0014 "Library iterators".
  Decision 2 holds for slice elements and map values; map keys, which are
  always basic types in GBC, are yielded as copies, so
  `slices.Sorted(maps.Keys(&m))` needs no clone. Copy-element and
  reference-collecting variants are picked by the checker (unexported
  `xCopy`/`xRef` functions of the package). Generic inference unifies
  `iter.Seq[T]` parameters with the yield function's parameters.
  `strings.SplitSeq`/`FieldsSeq` split the whole string when the loop
  starts (the results equal Go's lazy iterators).
* **Translator** (T4, T6): a literal returned as an `iter.Seq` /
  `iter.Seq2` stays a borrowing closure instead of becoming `&func`, so
  Go iterators translate unchanged; their owned yields are exact clones
  (`yield(i, clone(b.items[i]))`). Loop variables bound to elements a
  library iterator lends are references, cloned at the top of the body
  when Go's copy is kept or changed (0016 "Go 1.21-1.26 additions"). A
  Go `iter.Seq[T]` is kept as is rather than mapped to
  `iter.Seq[ref[T]]`: Go's iterators yield copies, which exact clones
  preserve; lending would change the iterator's signature for its other
  callers. Go by Example's range-over-iterators translates with `-rc`
  (its list's `head` and `tail` alias).
* **Diagnostics in the body** keep their positions, but a conflict
  between the body's captures and the iterator's borrows is reported at
  the range statement, where the body's closure is created. Moving a
  variable of the enclosing function inside the body is rejected like in
  any borrowing closure ("cannot move captured variable").

## Unresolved questions

* `iter.Pull` (decision 7).
* Whether `for x := range seq` should allow the body to `take` from a
  `mut[T]` yield value (moving elements out while iterating).
