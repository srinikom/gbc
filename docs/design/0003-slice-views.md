# 0003 — Slice views (`view[T]`, `mutview[T]`)

Status: accepted (M6). Builds on 0001 (ownership model).

## Motivation

In Go, `s[a:b]` creates a second slice header that aliases the backing
array of `s`. Writes through either alias are visible through the other, and
`append` on either may or may not reallocate, so whether the aliases still
share storage depends on capacity at run time. Without a tracing GC or
reference counting this cannot be made memory-safe: freeing the backing
store when one alias is dropped would leave the other dangling.

GBC therefore treats sub-slicing as **borrowing**: `s[a:b]` produces a
non-owning window into `s`'s elements that is checked by the borrow checker
exactly like `ref`/`mut`. Owned sub-slices are obtained explicitly with
`clone(s[a:b])`.

Existing Go programs reach GBC through the source translator
(`gbc translate`, M14, 0016), which rewrites `[]T` parameters that are only read or written in
place into `view[T]`/`mutview[T]`. Direct Go compatibility of view-using code
is therefore not a goal. Since M53 that translation is how user code is
compiled: Go source, with `view[T]` written by hand only in the
escape-hatch dialect (0040; examples below).

## Types

| Type | Meaning | Copy | Drop | Zero value |
|---|---|---|---|---|
| `view[T]` | shared, read-only window of contiguous `T` elements | yes | no | none |
| `mutview[T]` | exclusive, writable window | no (moves; reborrowed implicitly when passed) | no | none |

Views are **reference types**: the same placement rules as `ref`/`mut` apply.
They may be locals, parameters and single results, and may not be stored in
struct fields, slices, arrays, boxes, or other references. (Since M10,
0008-lifetimes.md: also several results and fields of borrowing structs.)

Representation: `{T *ptr; int64 len}`. Views have no capacity.

## Creating views

| Expression | Type | Borrows |
|---|---|---|
| `s[a:b]`, `s[a:]`, `s[:b]`, `s[:]` (s a slice or array, possibly through ref/mut/box) | `view[T]` | `s` shared |
| `mut(s[a:b])` | `mutview[T]` | `s` exclusively |
| `v[a:b]` (v a view) | `view[T]` | reborrow of `*v` |
| `mut(m[a:b])` (m a mutview) | `mutview[T]` | exclusive reborrow of `*m` |
| `&s` where `view[T]` expected (s a `[]T`) — via `ref[[]T]` coercion | `view[T]` | `s` shared |

Coercions at assignments, arguments and returns:

* `mutview[T]` → `view[T]` (shared reborrow, like `mut[T]` → `ref[T]`);
* `ref[[]T]` / `mut[[]T]` → `view[T]`; `mut[[]T]` → `mutview[T]`;
* `mutview[T]` arguments are reborrowed implicitly, so the caller keeps
  its view.

Bounds `0 ≤ a ≤ b ≤ len` are checked at run time; a violation panics with
`runtime error: slice bounds out of range [a:b] with length n`
(a recoverable panic since M11, see 0009). Three-index slices `s[a:b:c]` are rejected (no capacity).
Slicing strings is unchanged: it copies and yields an owned `string`.

## Operations

* `len(v)`; `cap(v)` is rejected.
* `v[i]` reads an element (bounds-checked); `m[i] = x` writes through a
  `mutview`; writes through a `view` are mutability errors. Elements cannot
  be moved out of a view (use `take(m[i])` on a `mutview`, or `clone`).
* `&v[i]` / `mut(m[i])` borrow an element (reborrows of the view).
* `for i := range v`, `for i, x := range v` (x requires a copyable element
  type, as for slices).
* `clone(v)` returns a new owned `[]T` (deep copy; element type must be
  cloneable).
* `copy(dst, src) int` copies `min(len(dst), len(src))` elements and returns
  the count. `dst` must be writable: a `mutview` (`mut(s[a:b])`), or a
  slice variable, which is borrowed mutably for the call. A sub-slice
  `s[a:]` is a shared view, so `copy(s[a:], x)` is rejected ("cannot copy
  into shared view s[a:]; use a mutable view mut(s[a:b])"; corrected
  2026-12-04, the text said a slice expression was borrowed mutably,
  which the compiler never did); `src` may be any view,
  slice or array, which is borrowed shared. Elements needing cleanup are
  cloned into place after the old destination elements are destroyed.
* Views print like slices with `fmt` (`[1 2 3]`).
* `append` to a view is rejected: a view is a fixed window and cannot grow
  the slice it borrows. Append to the owning slice, or `clone` first.

## Borrow-checking rules

A view creation is a loan on the **whole** source place (`s`, or `*r` for a
reference, or `*v` for a view), shared for `view` and exclusive for
`mutview`. The existing NLL machinery then gives:

* growth invalidation: `s = append(s, x)`, `s = nil`, moving `s`, or `s`
  going out of scope while a view of it is live are errors;
* writes `s[i] = x` while a `view` is live, and any use of `s` while a
  `mutview` is live, are errors;
* two live `mutview`s of the same slice conflict, even if their windows are
  disjoint (elements are not split; see "Unresolved");
* a returned view must derive from a reference or view parameter;
  returning a view of a local slice is a lifetime error.

## Examples

Since M53 user code is Go: a function takes `[]T`, and the translator
infers `view[T]` for a parameter that is only read, `mutview[T]` for one
written in place, and a view result that borrows from its parameter
(0016, 0025). `view[T]` and `mutview[T]` are written by hand only in the
escape-hatch dialect (a `//go:build gbc` file, 0040 decision 5).

Accepted (Go):

```go
func sum(v []int) int { // view[int]: only read
	t := 0
	for _, x := range v {
		t += x
	}
	return t
}

func fill(m []int, x int) { // mutview[int]: written in place
	for i := range m {
		m[i] = x
	}
}

func tail(v []int) []int { return v[1:] } // borrows from v

func main() {
	s := []int{1, 2, 3, 4}
	fmt.Println(sum(s[1:3]))          // 5
	fill(s[2:], 0)                    // s == [1 2 0 0]
	fmt.Println(tail(s))              // [2 0 0]
	part := append([]int{}, s[:2]...) // an owned copy
	n := copy(s[2:], part)            // s == [1 2 1 2]
	fmt.Println(n, s)
}
```

`gbc run` prints `5`, `[2 0 0]` and `2 [1 2 1 2]`, as `go run` does.
`gbc translate -emit-gbc` prints the inferred form:

```go
func sum(v view[int]) int { ... }
func fill(m mutview[int], x int) { ... }
func tail(v view[int]) view[int] { return v[1:] }

func main() {
	s := []int{1, 2, 3, 4}
	fmt.Println(sum(s[1:3]))
	fill(mut(s[2:]), 0)
	fmt.Println(tail(s[:]))
	part := append([]int{}, s[:2]...)
	n := copy(mut(s[2:]), part[:])
	fmt.Println(n, s)
}
```

Rejected (Go; `gbc check` output, each in its own `main`):

```go
s := []int{1, 2, 3}
v := s[1:]
s = append(s, 5)
fmt.Println(v)
// main.go:8:2: error[translate]: cannot translate: cannot assign to s because it is borrowed; a view or borrow of s is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)

s := []int{1, 2, 3, 4}
a := s[:2]
b := s[2:]
a[0] = b[0]
// main.go:8:7: error[translate]: cannot translate: cannot borrow s as shared because it is also borrowed as mutable

func bad() []int {
	s := []int{1}
	return s[:]
}
// main.go:7:9: error[translate]: cannot translate: cannot use s[:] (type view[int]) as type []int in return statement; a sub-slice borrows its slice in GBC (add //gbc:clone above line 7 to copy it, which changes behavior if either is modified afterwards)

s := []int{1, 2, 3}
v := s[1:]
v = append(v, 1)
// main.go:8:13: error[translate]: cannot translate: cannot append to a view: v borrows a fixed window of a slice; append to the owning slice, or copy it first (//gbc:clone on the statement that makes it)
```

Two rules apply only to views written by hand, in the escape-hatch
dialect (Go has no read-only slice, and a Go struct's slice field owns
it unless the struct is `//gbc:borrows`, 0025):

```go
//go:build gbc

v := s[:]
v[0] = 1 // error[mutability]: cannot assign to v[_]: v is a shared view

type T struct{ v view[int] }
// error[unsupported]: reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in a struct field unless the struct declares lifetime parameters (type S[a lifetime] struct{ f ref[T, a] })
```

(`gbc check -lang=gbc`; the dialect and the constructs Go input cannot
state: docs/limitations.md, "Go input cannot state these GBC
constructs".)

## Ownership invariants

* A view never owns elements; creating, copying, or discarding a view
  performs no allocation or cleanup.
* While any view of `s` is live, `s`'s backing store is neither freed nor
  reallocated (all such operations are writes/moves/drops of `s`, which
  conflict with the loan).
* Exclusive access through a `mutview` excludes all other access to `s`.

## Compatibility impact

Go code using `s[a:b]` on slices compiles only when the result is used
within the rules above; functions must declare `view[T]`/`mutview[T]`
parameters where Go would take `[]T`. Programs that rely on aliasing after
`append`, on three-index slices, or on `cap` of sub-slices are rejected.

## Unresolved questions

* ~~Disjoint mutable windows (`split(mut(s), i) (mutview[T], mutview[T])`) for
  divide-and-conquer algorithms; requires multiple reference results and is
  deferred to M10 (lifetime annotations).~~ Done in M10: `split(v, i)`
  (0008-lifetimes.md).
* Whether `[]T` arguments should coerce to `view[T]` without `[:]`
  (a translator can insert `[:]`; implicit borrowing of owned values would
  hide a borrow in what looks like a move).
* Byte views of strings (`view[byte]` from a `string`) for zero-copy
  parsing.

## Amendment (2026-12-06, M91, 0066 decision 1)

`s = s[:hi]` and `return s[:hi]` (low bound absent or 0) on an owned
slice `[]T` whose elements own nothing (numbers, bools, structs and
arrays of them) are not views: they resize `s` in place up to
`cap(s)`, zeroing the slots between the old length and `hi`
(`runtime error: slice bounds out of range [:hi] with capacity c`
beyond it). Views keep the rules above (bounded by the length); slices
of owning elements keep the view rule (docs/design/0066-translator-corpus-gaps-3.md).
