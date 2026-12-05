# 0026 — Borrowing generics

Status: implemented (M24, 2026-11-16). Builds on 0008 (lifetimes, borrowing structs) and
0023 (generics).

## Motivation

0023 left two restrictions that block ordinary generic code:

```go
type Iter[T any, a lifetime] struct{ s view[T, a]; i int }
// error[unsupported]: a declaration cannot have both type parameters and lifetime parameters

func Max[S ~[]E, E cmp.Ordered](s ref[S]) E
func Min[T Lesser[T]](a, b ref[T]) ref[T]
// error[unsupported]: constraints that refer to type parameters are not supported
```

The first rules out generic iterators, cursors and views over generic
data, and blocks the translator (0025) on generic Go structs that borrow.
The second rules out the `[S ~[]E, E any]` and `interface{ Less(T) bool }`
shapes that Go's `slices`-style code is written in.

## Decisions

1. **Lifetime parameters on generic declarations.** A type-parameter list
   may declare lifetimes after its type parameters:
   `func F[T C, a lifetime](…)`, `type G[K comparable, V any, a lifetime]
   struct{…}`. Lifetimes before a type parameter are rejected. Methods take
   both from the receiver type (`func (it mut[Iter[T, a]]) Next() (ref[T,
   a], bool)`).
2. **Type arguments stay owned** (0023): a type parameter never stands
   for a reference, view, borrowing closure or borrowing struct. Borrowing
   is written in the generic code (`ref[T, a]`, `view[T, a]`), so the
   archetype rules of 0023 are unchanged and 0008's rules for borrowing
   structs apply as written (reference fields name the struct's
   lifetimes; one level of borrowing; no storage in slices, maps, boxes,
   owned interfaces or owning closures).
3. **Instantiation.** Explicit instantiation lists the type arguments,
   optionally followed by lifetimes where named lifetimes are in scope
   (`Iter[int]`, `Iter[int, a]`); omitted lifetimes are elided as for
   non-generic borrowing structs. Type inference is unchanged: lifetimes
   are never inferred from or into type arguments.
4. **Definition-site checking** extends to lifetimes: the archetype
   instance of a generic declaration is borrow checked with parameter
   origins (0008), so a lifetime error is reported once, at the generic
   code; instances are checked again like any code.
5. **Constraints may refer to the declaration's type parameters**:
   type-set terms (`S ~[]E`, `M ~map[K]V`), methods mentioning them
   (`interface{ Less(o ref[T]) bool }`), and instantiated generic
   interfaces (`[T Lesser[T]]`). Satisfaction substitutes the type
   arguments into the constraint first. Archetypes see the substituted
   constraint (`S`'s underlying type is `[]E` for the archetype of `E`).
6. **Core-type inference** (Go's rule): an untyped parameter whose
   constraint has a core type is inferred from it, so `Max(&xs)` with
   `xs []int` infers `S = []int`, `E = int`.

## Accepted examples

Go (since M53). The translator infers the borrowing generic struct and
its method from the body (0025), and constraints that refer to type
parameters are Go's own:

```go
type Iter[T any] struct {
	s []T
	i int
}

func (it *Iter[T]) Next() (*T, bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false
	}
	it.i++
	return &it.s[it.i-1], true
}

type Number interface{ ~int | ~float64 }

func Max[S ~[]E, E Number](s S) E {
	m := s[0]
	for _, x := range s {
		if x > m {
			m = x
		}
	}
	return m
}

type Lesser[T any] interface{ Less(o T) bool }

type Age int

func (a Age) Less(o Age) bool { return a < o }

func Smaller[T Lesser[T]](a, b T) bool { return b.Less(a) }

func main() {
	xs := []int{1, 2}
	it := Iter[int]{s: xs[:]}
	v, _ := it.Next()
	fmt.Println(*v)                      // 1
	fmt.Println(Max([]int{3, 9, 2}))     // 9: S = []int, E = int
	fmt.Println(Smaller(Age(3), Age(2))) // true
}
```

`gbc translate` reports:

```
type Iter[T any, a lifetime] struct { s view[T, a]; i int }
func (it mut[Iter[T, a]]) Next() (ref[T, a], bool)
func Max(s ref[S]) E
func Smaller(a T, b ref[T]) bool
```

(With `E cmp.Ordered`, `m := s[0]` is rejected, "cannot copy element of
non-copyable type E out of *s": the type set includes owned strings,
docs/limitations.md.)

A result borrowing one of several parameters of a generic function
is `//gbc:result borrows(x)` since M59 (amendment below); references
in generic interface methods have no Go form; the escape-hatch dialect
(a `//go:build gbc` file) writes them (docs/limitations.md, "Go input
cannot state these GBC constructs"):

```go
//go:build gbc

type Iter[T any, a lifetime] struct {
	s view[T, a]
	i int
}

func (it mut[Iter[T, a]]) Next() (ref[T, a], bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false // (as in bench/tokenize.go; panics when empty)
	}
	it.i++
	return &it.s[it.i-1], true
}

func Larger[T cmp.Ordered, a lifetime](x ref[T, a], y ref[T]) ref[T, a] { … } // returns only x-derived

type Lesser[T any] interface{ Less(o ref[T]) bool }
func Min[T Lesser[T]](a, b ref[T]) ref[T] { if b.Less(a) { return b }; return a }

func Max[S ~[]E, E cmp.Ordered](s ref[S]) E { … }
m := Max(&[]int{3, 9, 2}) // S = []int, E = int
```

## Rejected examples

GBC form (escape-hatch dialect):

```go
type Bad[a lifetime, T any] struct{ … }  // error[type]: lifetime parameters must follow type parameters
var it Iter[ref[int]]                      // error[type]: … type arguments must be owned types (0023)
type Keep[T any, a lifetime] struct{ r ref[Iter[T, a], a] } // error[lifetime]: one level of borrowing (0008)
func Pick[T any, a lifetime](x ref[T, a], y ref[T]) ref[T, a] { return y } // error[lifetime]: result has lifetime a, y does not carry it
Max(&[]Point{})                            // error[type]: Point does not satisfy cmp.Ordered
```

## Ownership invariants

Unchanged from 0008 and 0023: a type parameter is an owned type; every
reference in generic code carries a lifetime checked at the definition
and in every instance; monomorphized instances are checked like
hand-written code.

## Compatibility impact

Purely additive. Generic Go code in the `[S ~[]E, E any]` style and
generic structs over borrowed data now compile or translate.

## Implementation notes

* Instances keep the lifetime fields of the declaration's parameter list,
  so an instance is an ordinary lifetime-parameterized struct or function
  (0008's checks apply unchanged); `Iter[int, a]` passes the trailing
  arguments as lifetime arguments and spells instances `Iter[int, a]`.
* A constraint that refers to type parameters is resolved per list of
  type arguments with the parameters bound; archetypes of such parameters
  are created as placeholders and filled from the substituted constraint.
* `&S{...}` of a (plain or generic) borrowing struct is rejected like the
  type `*S` (a pre-existing gap found while writing the tests).
* `gbc translate` turns generic Go structs that borrow into borrowing
  generic structs (0025).

## Tests

* `testdata/gbcsyntax/run/generics_borrow.go`: a generic iterator advanced while
  earlier elements are in use, `Larger[T, a]`, a generic borrowing struct
  with `Drop`.
* `testdata/run/generics_constraints.go` (`// gocompat`) and
  `generics_constraints_gbc.go`: `~[]E`, `~map[K]V`, `cmp.Ordered`,
  `Lesser[T]`, core-type inference, generic callers by implication.
* `testdata/gbcsyntax/fail/generics_lifetimes_types.go`, `generics_borrow.go`,
  `generics_borrow_types.go`, `generics_constraints.go` (GBC syntax since
  M53 T6); `testdata/fail/borrow_box_lit.go`.
* `testdata/translate/generic_iter.go`.
* No regression in `bench/generics.go` or `BenchmarkCompile`
  (docs/performance.md).

## Unresolved questions

* Borrowed type arguments (`Stack[ref[int]]`): would need a second kind of
  type parameter that cannot be stored in containers; not planned.
* Generic function values (queued as M28) and generic `sort`/`slices`
  library code (queued as M29).
* Generic methods (Go has none) and generic type aliases (rare in Go).

## Amendment (2026-12-05, delegated): directives on generic declarations

M59 (docs/design/0045-generic-and-map-borrows.md decisions 1-5) gives
Go input decision 1's lifetimes: `//gbc:borrows` (and `//gbc:borrows k
v`) on a generic type and `//gbc:result borrows(x)` on a generic
function lower to lifetimes after the type parameters, including the
generic constructor of a `//gbc:borrows` struct (`func NewIter[T any,
a lifetime](s view[T, a]) Iter[T, a]`). Go callers never name lifetimes
(decision 3). Decision 2 is unchanged: a borrowing struct as a type
argument is rejected by the translator ("cannot be used as a type
here") and by the checker. Fixtures: `testdata/translate/generic_borrows.go`,
`testdata/run/generic_borrows.go`, `testdata/fail/generic_borrows.go`,
`generic_borrows_types.go`, `testdata/translate/fail/generic_borrows_bad.go`.
