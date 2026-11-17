# 0030 — Generic sort and slices library; the swap idiom

Status: accepted (M29, 2026-11-16). Builds on 0014 (stdlib), 0023 and
0026 (generics), 0029 (generic function values), 0003 (views).

## Motivation

`sort` and `slices` are compiler built-ins: a table in the checker
(`internal/types/generic.go`) and per-type C helpers in codegen (0014).
Every new function needs compiler work, their sorts are always stable
(Go's `sort.Slice` and `slices.Sort` are not, so ties come out in a
different order than in Go), and `sort.Sort` with `sort.Interface` is
missing. Since M24 GBC generics could express most of them, except one
thing: a generic sort must exchange two elements whose type may have a
destructor, and `s[i], s[j] = s[j], s[i]` is two moves out of a view,
rejected for a type parameter.

## Decisions

1. **The swap idiom.** An assignment `p, q = q, p` whose two left-hand
   places `p` and `q` are exactly the right-hand operands swapped, and of
   the same type `T`, is an in-place exchange for every `T` (not only
   Copy types): nothing moves out and no destructor runs. Places are
   variables, fields, index expressions of slices, arrays and
   `mutview`s, and dereferences of `mut` references or boxes. Both must
   be writable (a `view`/`ref` place is rejected as any write is); the
   borrow checker treats the statement as a write to each place
   (conflicting loans are errors). `s[i], s[j]` of one slice or view is
   allowed (two element places, bounds-checked; `i == j` exchanges an
   element with itself, a no-op). For Copy types the result is Go's;
   other parallel assignments keep today's rules.
2. **Library code.** `sort` and `slices` become GBC packages in
   `stdlib/_src/sort` and `stdlib/_src/slices`, written with generics and
   keeping 0014's signatures (views for read-only slices, `mutview` for
   sorts, element-borrowing comparators `func(a, b ref[T]) bool` /
   `func(a, b ref[T]) int`). The compiler's tables and C helpers for them
   are removed.
3. **Go's algorithms.** The sorts port Go's code: pattern-defeating
   quicksort (`pdqsort`, deterministic as in Go) for `sort.Ints`,
   `sort.Strings`, `sort.Float64s`, `sort.Slice`, `sort.Sort`,
   `slices.Sort` and `slices.SortFunc`; insertion sort plus `symMerge`
   for `sort.SliceStable`, `sort.Stable` and `slices.SortStableFunc`.
   Results equal Go's, ties included. This changes GBC's behavior: before
   M29 `sort.Slice` and `slices.Sort` were stable.
4. **`sort.Interface`.** `sort.Sort(mut(x))`, `sort.Stable(mut(x))` and
   `sort.IsSorted(&x)` with `Len() int`, `Less(i, j int) bool` and a
   mutating `Swap(mut, i, j int)` (0005's `mut`-marked interface method).
5. **Performance rule.** For each function, the generic code must run
   within 10% of the built-in on `bench/textproc.go`, `bench/generics.go`
   and a sort benchmark (best of 3, `-release`); a function that misses
   keeps its built-in, recorded in 0014 and docs/performance.md.

6. **Copy-dependent signatures stay built-in** (added 2026-11-17, M29
   plan change). `slices.Contains`, `Index` and `BinarySearch` take
   their value by value for Copy `T` and as `ref[T]` otherwise, and
   `Max`/`Min` return `T` or `ref[T]` the same way (0014). A generic
   signature fixes one mode for every instance, so these five remain
   compiler built-ins, listed as exceptions in 0014. Moving them needs
   implicit borrows of Copy arguments for `ref[T]` parameters, a
   language-wide question queued as M32.

## Accepted examples

```go
func Reverse[T any](s mutview[T]) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i] // exchange, even if T has a destructor
	}
}
a, b = b, a                       // two owned strings: exchanged, nothing dropped
p.left, p.right = p.right, p.left // fields of a mut[Node]

type byAge []Person
func (s ref[byAge]) Len() int           { return len(*s) }
func (s ref[byAge]) Less(i, j int) bool { return (*s)[i].Age < (*s)[j].Age }
func (s mut[byAge]) Swap(i, j int)      { (*s)[i], (*s)[j] = (*s)[j], (*s)[i] }
sort.Sort(mut(people))
```

## Rejected examples

```go
func f(s view[Res]) { s[0], s[1] = s[1], s[0] } // error[mutability]: cannot assign to s[0] (s is a view)
a, b = b, c                                      // not the idiom: error[move] as today when T is not Copy
x, y = y, x                                      // error[type]: x and y have different types (as today)
r := &a; a, b = b, a; use(r)                     // error[borrow]: cannot assign to a because it is borrowed
```

## Ownership invariants

* The exchange keeps every value with exactly one owner: the two places
  trade their values; no value is duplicated, dropped or left moved-from.
* A panic cannot interrupt an exchange half-way (it is a byte swap after
  the bounds checks).
* Library sorts only borrow elements for comparisons and exchange them
  in place: no element is copied, cloned or dropped by sorting.

## Compatibility impact

* Additive for the swap idiom and `sort.Interface`.
* Behavior change: `sort.Slice`, `slices.Sort`, `slices.SortFunc` and
  `sort.Ints`/`Strings`/`Float64s` order equal elements like Go
  (unstable), no longer stably. Programs that relied on GBC's stability
  must use the `Stable` variants, as in Go.

## Unresolved questions

* `slices.Insert`, `Delete`, `Compact` and other functions that change a
  slice's length (they need an owned `mut[[]T]` parameter and drop
  elements).
* `sort.Slice` keeps a typed slice parameter instead of Go's `any`.
