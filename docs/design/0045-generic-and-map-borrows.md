# 0045 — Generic borrows and map-entry borrows in Go source

Status: accepted (delegated by the human, 2026-12-05); decisions 1-9
implemented (M59 T1-T3). Plan:
M59-generic-and-map-borrows. Builds on 0007 (maps), 0023 (generics),
0025 (translator lifetimes), 0026 (borrowing generics), 0040 (Go source
mode, directives) and 0049 (named lifetimes). Amends 0040's directive
list and 0007's "no Go form" note.

## Motivation

GBC syntax writes borrowing generic declarations (0026:
`type Iter[T any, a lifetime]`, `func Larger[T cmp.Ordered, a
lifetime](x ref[T, a], y ref[T]) ref[T, a]`) and functions returning
borrows of map entries (`func lookup(m ref[map[string]*C], k string)
ref[C] { return &*m[k] }`). Go input cannot state either:

```
main.go:8:1: error[translate]: //gbc:borrows: not supported on generic types
main.go:24:1: error[translate]: //gbc:result borrows(x): not supported on generic functions
main.go:12:47: error[translate]: cannot translate: r.byName[k] is not data of r (//gbc:result borrows(r))
```

and a type parameter that Go code copies is always inferred `copyable`
(0016, "Generics"), so a generic API cannot stay `any` and report the
copy in its body instead. These gaps keep fixtures and programs in the
escape-hatch dialect (docs/limitations.md, "Go input cannot state these
GBC constructs").

## Decisions

1. **`//gbc:borrows` on generic types.** The struct's lifetimes follow
   its type parameters (0026 decision 1): `//gbc:borrows` on `type
   Iter[T any] struct{ s []T; i int }` lowers to `type Iter[T any, a
   lifetime] struct{ s view[T, a]; i int }`; `//gbc:borrows k v`
   (0049) to `Pair[K any, k, v lifetime]`. A lifetime named like one of
   the type's type parameters is an error at the directive.
2. **Generic constructors.** A generic function returning the struct's
   literal (`func NewIter[T any](s []T) *Iter[T] { return &Iter[T]{s:
   s} }`) is a constructor as for non-generic borrowing structs (0040
   decision 4): `func NewIter[T any, a lifetime](s view[T, a]) Iter[T,
   a]`. Its result is the declared instance (`Iter[T, a]`, with the
   function's own type parameters), and the call-site rule (one
   variable, used through fields and methods) is unchanged.
3. **`//gbc:result borrows(x)` on generic functions.** As for other
   functions (0040 decision 4): the named lifetime follows the type
   parameters, `func Larger[T cmp.Ordered, a lifetime](x ref[T, a], y
   ref[T]) ref[T, a]`, and is the first of `a`, `b`, ... that is the
   name of no parameter and no type parameter. Methods of generic types
   already take the directive (their type parameters are the
   receiver's); nothing changes for them.
4. **Instantiation in Go callers.** Go code never names lifetimes:
   `Iter[int]{...}`, `NewIter(xs)`, `Larger[int](&n, &m)` lower to
   instances with elided lifetimes (0026 decision 3), inferred by the
   checker. Type inference is Go's.
5. **Type arguments stay owned** (0026 decision 2, unchanged). A Go
   type argument lowers as a type does anywhere (`*T` a box, `[]T` an
   owned slice); a borrowing struct as a type argument is rejected by
   the checker ("type arguments must be owned types"). So a `T` can
   never stand for a borrow, and no borrow escapes through a type
   parameter.
6. **Map-entry borrows: which Go expressions.** Go cannot address a map
   element (`&m[k]` is not Go), so map-entry borrows have three Go
   forms:
   * a local bound to an entry, `v := m[k]` or `v, ok := m[k]`, whose
     value is not copyable, and only read: an entry borrow `&m[k]`
     (inferred since M53; unchanged);
   * a local bound to a pointer entry `p := m[k]` (`map[K]*T`) and
     written through: `mut(m[k])` (inferred since M53; unchanged);
   * **new**: a function or method result under `//gbc:result
     borrows(x)` that is a map entry holding a pointer or a slice:
     `return x[k]` with `x` a map parameter, or `return
     r.byName[k]` with the map reached from the source `r` (a field
     path, as for `r.items[i]`), or a place inside such an entry
     (`&r.byName[k].n`, `r.lists[k][1:]`). The result borrows the
     map's entry: `ref[T]`/`mut[T]` for a `*T` value (returned as
     `&*x[k]` / `mut(*x[k])`), `view[E]`/`mutview[E]` for a `[]E` value
     (`x[k][:]` / `mut(x[k][:])`). A map source takes the mode `ref` or,
     when a caller writes through the result, `mut`.
   Entries holding structs or other non-pointer values have no Go form
   to return (Go code writes such entries back with `m[k] = v`); a
   method on the map type is the same as a function (its receiver is
   the source).
7. **What an entry borrow freezes: the whole map** (0007, unchanged).
   The checker treats a map as one place: while an entry borrow is
   live, inserting, assigning an entry (`m[k] = v`, `m[k]++`), deleting,
   `clear`, moving or reassigning the map, and any mutable borrow of it
   are rejected; a mutable entry borrow also excludes reads. This holds
   for pointer-valued entries too, though the boxes do not move when
   the table grows: an overwrite or delete destroys the box. Through a
   source `r`, the result borrows `r` as any `//gbc:result` does.
8. **Missing keys.** A returned entry borrow is a GBC reference, never
   nil. A shared result of a `*T` entry whose key is missing (or whose
   value is nil) panics at the return with Go's nil-dereference message,
   where Go returns nil (and panics later only if the caller
   dereferences it); a mutable one panics with "mutable borrow of missing
   map key". A `[]E` entry with a missing key lends an empty view (Go's
   nil slice, `len` 0). Callers comparing the result with nil are
   rejected as for any `//gbc:result` (references are not nil). This is
   documented in docs/directives.md; it never reads memory that is not
   there.
9. **`//gbc:any T [U ...]`** on a generic function or type keeps the
   named type parameters constrained by `any`: the translator does not
   strengthen them to `copyable` (0016), so a copy, take or zero value
   of `T` in the body is GBC's error at that statement instead of a
   constraint that every instantiation must meet. It is a pin (as
   `//gbc:param`): it never makes the checker accept more, only reports
   where the generic code copies. An unknown name, a type parameter
   whose constraint is not `any`, or a non-generic declaration is an
   error at the directive. On a type, it covers the methods (whose type
   parameters are the receiver type's).

## Accepted examples

Go:

```go
//gbc:borrows
type Iter[T any] struct {
	s []T
	i int
}

func NewIter[T any](s []T) *Iter[T] { return &Iter[T]{s: s} }

func (it *Iter[T]) Next() (*T, bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false
	}
	it.i++
	return &it.s[it.i-1], true
}

//gbc:result borrows(x)
func Larger[T cmp.Ordered](x, y *T) *T {
	if *x >= *y {
		return x
	}
	return x
}

type Counter struct{ N int }

type Registry struct {
	byName map[string]*Counter
}

//gbc:result borrows(r)
func (r *Registry) Get(name string) *Counter { return r.byName[name] }

func main() {
	xs := []int{1, 2, 3}
	it := NewIter(xs)
	a, _ := it.Next()
	b, _ := it.Next()
	fmt.Println(*a, *b) // 1 2: a stays valid while Next runs again

	n, m := 7, 9
	r := Larger(&n, &m)
	m = 20 // r borrows n only
	fmt.Println(*r, m)

	reg := Registry{byName: map[string]*Counter{"a": {1}}}
	c := reg.Get("a")
	c.N++ // writes the entry in place
	fmt.Println(reg.byName["a"].N) // 2
}
```

lowers to

```
type Iter[T any, a lifetime] struct { s view[T, a]; i int }
func NewIter[T any, a lifetime](s view[T, a]) Iter[T, a]
func Larger[T cmp.Ordered, a lifetime](x ref[T, a], y ref[T]) ref[T, a]
func (r mut[Registry]) Get(name string) mut[Counter] { return mut(*r.byName[name]) }
```

```go
//gbc:any T
func Fill[T any](xs []T, v T) {
	for i := range xs {
		xs[i] = v // GBC: error, T may stand for a type with a destructor
	}
}
```

## Rejected examples

Go (`gbc check`):

```go
reg := Registry{byName: map[string]*Counter{"a": {1}}}
c := reg.Get("a")
reg.byName["b"] = &Counter{2} // error[borrow]: c still borrows reg
fmt.Println(c.N)

c2 := lookup(m, "a")          // //gbc:result borrows(m) on lookup
delete(m, "a")                // error[borrow]: cannot delete from map m because it is borrowed
clear(m)                      // error[borrow]
m2 := m                       // error[borrow]: cannot move out of m because it is borrowed
fmt.Println(c2.N)

it := NewIter(xs)
a, _ := it.Next()
xs[0] = 5                     // error[borrow]: a borrows xs
fmt.Println(*a)

r := Larger(&n, &m)
n = 1                         // error[borrow]: r borrows n
fmt.Println(*r)

var keep Iter[int]
{
	ys := []int{1}
	keep = Iter[int]{s: ys}   // error[lifetime]: ys does not live long enough
}
fmt.Println(keep.i)

//gbc:borrows
type Tok struct{ src []byte }
var box Box[Tok]              // error[type]: type arguments must be owned types

//gbc:result borrows(x)
func Pick[T any](x, y *T) *T { return y } // error[translate]: y is not data of x
```

## Ownership invariants

Unchanged: a type parameter is an owned type (0023, 0026); every
reference in generic code carries a lifetime checked at the definition
and in every instance; an entry borrow is a loan on the whole map
(0007), ended by nothing but its last use, and every write to the map
needs that loan to be dead. The translator only chooses GBC signatures;
the checker decides, so no translator rule can accept a dangling
borrow.

## Compatibility impact

Additive. Programs that were rejected ("not supported on generic
types/functions", "not data of r") now translate when the directive is
right, and are rejected by the checker otherwise. `//gbc:any` only
turns an inferred `copyable` into the checker's error in the body.

## Implementation notes

* T1 (decisions 1-5): `internal/translate/borrowsdir.go` accepts
  `//gbc:borrows` on generic types and generic constructors (the result
  is the declared instance, `Iter[T, a]`, not the generic type);
  `insertLifeParams` (refresults.go) puts a function's lifetimes after
  its type parameters, for narrowed `//gbc:result` functions and
  constructors; a narrowed lifetime skips type-parameter names; a
  lifetime named like a type parameter of the struct or of a
  constructor is an error at the directive. The struct-use check now
  sees multi-argument instances (`Pair[K, V]`, an `ast.IndexListExpr`),
  which it treated as a misplaced use before. Fixtures:
  `testdata/translate/generic_borrows.go`, `testdata/run/generic_borrows.go`
  (gocompat), `testdata/fail/generic_borrows.go`,
  `generic_borrows_types.go`, two cases in `adversarial.go`,
  `testdata/translate/fail/generic_borrows_bad.go`.
* T2 (decisions 6-8): `//gbc:result borrows(x)` takes a map source
  (mode `ref`, `mut` when a caller writes through the result);
  `paramDerived` treats an element holding a pointer or slice of a map,
  slice or array of the source as its data (with the directive only);
  `placeReturns` lowers a returned element or field holding a box to
  `&*e`/`mut(*e)` and one holding a slice to `e[:]`/`mut(e[:])`. The
  last also fixes returning a box or slice field of the source (`return
  r.current`, `return b.data`), which failed with "cannot use b.data
  (type []uint8) as type view[uint8]". Fixtures:
  `testdata/run/map_entry_borrows.go` (gocompat, missing key recovered),
  `testdata/translate/map_entry_borrows.go`,
  `testdata/fail/map_entry_borrows.go`, two cases in `adversarial.go`.
* T3 (decision 9): `internal/directive` validates `//gbc:any` (a
  function or type with type parameters, names constrained by `any` or
  `interface{}`); `planAnyDirs` (constraints.go) records the named type
  parameters and `markCopyable` leaves them alone; `apiPin` makes it
  never stale on exported declarations. Fixtures:
  `testdata/fail/generic_any.go`, `testdata/translate/fail/any_bad.go`,
  `testdata/gosrc/stale_any.go` (`TestStaleAny`), `TestAny`
  (internal/directive). The checker's messages for a moved `T` keep
  their generic advice ("add //gbc:clone"), which cannot help a `T`
  constrained by `any`. Not tested in `gbc.hints`.
* Found and left (a rejection, so safe; not generic-specific): a
  `//gbc:borrows` constructor called with a parameter of the calling
  function (`func f(ws []W) { it := NewIter(ws) ... }`) makes that
  parameter owned, so the caller's slice is "used after it was moved".

## Unresolved questions

* Returning borrows of struct-valued entries (`map[K]S`): no Go
  expression; a value result marked as a borrow would change call
  sites (they would hold a reference where Go holds a copy). Not
  planned.
* Inferring map-entry results without the directive (0025 infers slice
  and pointer results of functions): left to the directive, so the
  existing advice (`//gbc:clone`, `//gbc:shared`) stays the default.
* Disjoint entry borrows (two entries mutably at once): 0007, open.
