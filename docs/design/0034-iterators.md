# 0034 — Range-over-func iterators

Status: accepted (M38, 2026-11-21). Builds on 0004 (closures), 0008 (lifetimes),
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

```go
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

total := 0
for v := range lst.All() {
	total += *v                 // the body may write enclosing variables
}
for n := range genFib() {
	if n >= 10 {
		break
	}
	fmt.Println(n)
}
keys := slices.Sorted(maps.Keys(&m))
```

## Rejected examples

```go
for v := range lst.All() {
	lst.Push(*v)               // error[borrow]: cannot borrow lst as mutable because it is borrowed (by the iterator)
}

var saved func(int) bool
seq := func(yield func(int) bool) { saved = yield } // error[lifetime]: yield does not live long enough

func leak(xs []int) iter.Seq[int] {
	return func(yield func(int) bool) { ... xs ... } // error[lifetime]: xs is destroyed at the end of leak (return an owning iterator: *func)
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

## Unresolved questions

* `iter.Pull` (decision 7).
* Whether `for x := range seq` should allow the body to `take` from a
  `mut[T]` yield value (moving elements out while iterating).
