# 0030 — Generic sort and slices library; the swap idiom

Status: implemented (M29, accepted 2026-11-16, implemented 2026-11-17). Builds on 0014 (stdlib), 0023 and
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

Go (since M53):

```go
type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

func Reverse[T any](s []T) { // s mutview[T]
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i] // exchange, even if T has a destructor
	}
}

type Node struct{ left, right string }

type Person struct {
	Name string
	Age  int
}

type byAge []Person

func (s *byAge) Len() int           { return len(*s) }
func (s *byAge) Less(i, j int) bool { return (*s)[i].Age < (*s)[j].Age }
func (s *byAge) Swap(i, j int)      { (*s)[i], (*s)[j] = (*s)[j], (*s)[i] }

func main() {
	rs := []Res{{"a"}, {"b"}}
	Reverse(rs)
	fmt.Println(rs[0].name, rs[1].name) // b a
	a, b := "x", "y"
	a, b = b, a // two owned strings: exchanged, nothing dropped
	p := &Node{"l", "r"}
	p.left, p.right = p.right, p.left // fields of a mut[Node]
	fmt.Println(a, b, *p) // y x {r l}
	people := byAge{{"a", 30}, {"b", 20}}
	sort.Sort(&people)
	fmt.Println(people) // [{b 20} {a 30}]
}
```

`gbc run` prints `drop b` and `drop a` at the end, once each.
`gbc translate` reports `func Reverse(s mutview[T])`, `func (s
ref[byAge]) Len() int` and `func (s mut[byAge]) Swap(i, j int)`.
(Go's usual value receivers on `byAge` are not translated yet: they
lower to `view[Person]` receivers, which GBC rejects.)

## Rejected examples

GBC form (escape-hatch dialect, a `//go:build gbc` file; Go input
infers a written slice parameter `mutview`, and its other rejections
are go/types' or the move rules of 0001):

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

## Implementation notes

* The swap idiom is recognized in IR lowering (`sameValue` in
  `internal/ir/lower.go` compares the two places, including computed
  indices such as `s[j-1]`) and lowered to a bytewise exchange after both
  bounds checks; the borrow checker sees two writes.
* `stdlib/_src/slices` and `stdlib/_src/sort` port Go's
  `zsortordered.go`, `zsortanyfunc.go`, `zsortfunc.go` and
  `zsortinterface.go`. `sort.Ints`/`Strings`/`Float64s` and the
  `*AreSorted` functions call `slices.Sort`/`IsSorted`, as Go 1.22+ does.
* Built-ins kept under decision 5 (docs/performance.md "Generic slices
  (M29 T2)", "Generic sort (M29 T3)"): `slices.SortStableFunc` and
  `sort.SliceStable` (the in-place symMerge port ran 73–74% slower than
  the buffered merge sort; both are stable, so results are Go's either
  way) and `slices.IndexFunc`/`ContainsFunc` (+16%). With decision 6's
  five, `types.genericFns` lists the nine compiler-provided functions;
  everything else of the two packages is library code.
* The translator reads `slices`/`sort` signatures from the library
  source, like the other standard packages.

## Tests

* Run fixtures: `swap_idiom.go` (strings, slices, fields, arrays,
  generic `mut[T]` places, a bubble sort with computed indices,
  destructor counter), `slices_library.go` and `sort_interface.go`
  (elements with `Drop`: sorting drops nothing; `sort.Sort`/`Stable`
  with a `mut` `Swap`), each with a Go twin; `swap_idiom_copy.go`
  (gocompat: compiled by Go too); `slices.go`, `std_sort.go`,
  `sort_panic.go` (a
  panicking comparator leaves every element in place exactly once).
* Fail fixtures: `swap_idiom.go` (view places, non-matching operands,
  borrowed places), `swap_idiom_types.go`, `sort_types.go`,
  `sort_borrow.go`.
* `TestStdDifferentialSort`: seeded inputs with many ties (mod-3 and
  string-length comparators) through every sort, `SortFunc`/
  `SortStableFunc`, `sort.Sort`/`Stable` via `sort.Interface`, `Search`,
  the `IsSorted` variants, `Equal`, `Reverse`: output identical to Go's.
* Benchmarks: `bench/sorting.go` (one phase per function group, Go twin
  `bench/go/sorting.go`), `bench/textproc.go`, `bench/generics.go`.

## Unresolved questions

* `slices.Insert`, `Delete`, `Compact` and other functions that change a
  slice's length (they need an owned `mut[[]T]` parameter and drop
  elements).
* `sort.Slice` keeps a typed slice parameter instead of Go's `any`.
