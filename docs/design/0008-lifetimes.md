# 0008 — Lifetime annotations

Status: implemented (M10). Builds on 0001 (ownership, returned references),
0003 (views), 0004 (closures), 0005 (interfaces).

## Motivation

Until M10 references could only live in locals, parameters and single
results, and a returned reference was assumed to borrow from *every*
reference argument. That is sound and needs no annotations, but it rules
out:

* precise results (`pick(a, b)` that only ever returns `a` still keeps `b`
  borrowed);
* structs holding references: iterators, cursors, tokenizers over a
  borrowed buffer, "context" structs — common in Go code, and something
  the M14 translator has to produce for Go structs holding pointers;
* several reference results (`split`, `(ref[V], bool)`);
* function values, closures and interface methods returning references.

## Syntax

A **lifetime** names the region during which some borrowed data is valid.
Lifetimes are declared like type parameters with the constraint
`lifetime` and written as an optional second argument of a reference
type:

```go
func pick[a lifetime](x ref[S, a], y ref[S]) ref[S, a] { return x }

type Iter[a lifetime] struct {
	s view[int, a]
	i int
}

func NewIter[a lifetime](s view[int, a]) Iter[a] { return Iter[a]{s: s} }

// The receiver's type introduces a (as for Go generic methods).
func (it mut[Iter[a]]) Next() (ref[int, a], bool) { ... }
```

* `ref[T, a]`, `mut[T, a]`, `view[T, a]`, `mutview[T, a]`: a reference
  valid for lifetime `a`. Without the second argument the lifetime is
  *elided* (see below).
* `type N[a, b lifetime] struct{...}` declares a struct with lifetime
  parameters (a *borrowing struct*). It is used as `N[x, y]`, or as plain
  `N` with elided lifetimes. Since M21 Go type parameters are supported
  too, but one declaration cannot mix them with lifetime parameters
  (0023).
* Functions declare lifetimes in their type-parameter list; methods get
  them from the receiver type (`mut[Iter[a]]`). Lifetimes are in scope in
  the signature and the body (`var r ref[int, a]`), and are erased before
  code generation: they never change the representation.

There is no new token: `'a` would clash with Go rune literals, and the
bracket form matches `ref[T]`.

## Meaning in signatures

A function signature states where the references it returns, or stores
through its `mut` parameters, come from:

* **Results.** A result whose lifetimes are all named borrows only from
  the arguments whose parameter types carry one of those lifetimes. A
  result with any elided lifetime borrows from **all** reference-carrying
  arguments — exactly the pre-M10 rule, so unannotated code keeps its
  meaning.
* **Stores through `mut`.** If a parameter has type `mut[T]` and `T`
  carries named lifetimes, the callee may store into `*p` data from
  arguments carrying the same lifetimes; after the call the caller's
  value behind `p` borrows from them too. Elided lifetimes inside `T`
  allow no such stores (only reshuffling data `*p` already holds).
* Where a reference parameter's *own* lifetime is named, the result
  borrows the referent (`ref[S, a]`: the `S` itself); where only lifetimes
  *inside* the pointee are named (`mut[Iter[a]]` with result `ref[int, a]`)
  the result borrows what the pointee borrows, not the pointee — so the
  iterator can be advanced while the returned element is still in use.

Each elided lifetime in a parameter is distinct from every other lifetime.

### Callee checks

* A returned value may only borrow data behind reference parameters (as
  before) and, when its type's lifetimes are all named, only from the
  parameters carrying them: "cannot return a value borrowing from
  parameter y: the result type only allows lifetime a".
* A value stored behind a `mut` parameter must come from arguments with
  the lifetimes of that position; references to locals of the callee can
  never be stored there: "cannot store a reference to local variable x
  behind parameter it: it would outlive this function".

### Caller side

Precise provenance replaces "all arguments": `r := pick(&s1, &s2)` keeps
only `s1` borrowed. `v, ok := it.Next()` borrows the slice the iterator
was built from, not the iterator variable.

## Borrowing structs

* Fields of a struct with lifetime parameters may have reference types;
  each such field must name one of the struct's lifetimes (no elision in
  field types). A reference field may not point to a type that itself
  holds references (`ref[Iter[a], a]` as a field is rejected — one level
  of borrowing per struct), and `func` fields are not supported yet.
* A borrowing struct holds the loans of every reference stored in it. It
  is Copy when all its fields are Copy (so `mut` fields make it move-only).
  It has no zero value: `var it Iter` declares an uninitialized variable
  (as for references) that must be assigned before use, and struct
  literals must set every reference field.
* Borrowing structs may appear where references may: locals, parameters,
  results, receivers, fields of other borrowing structs, and behind
  `ref`/`mut`. They cannot be stored in slices, arrays, maps, boxes,
  owned interfaces or owning closures.
* A borrowing struct may declare `Drop`. Its destruction at scope end is
  then a *use*: the data it borrows must stay valid until the scope ends
  (the simple, sound alternative to Rust's drop check).
* Borrowing structs may be borrowed as interfaces (`ref[I]` of a
  borrowing struct holds the struct's loans), but methods whose
  non-receiver parameters mention named lifetimes cannot satisfy
  interface methods (an interface call cannot express the store).

## Multiple reference results and `split`

Functions may return several references (`(ref[K], ref[V])`,
`(ref[int, a], bool)`). The borrow checker treats the results of one call
as one value: each result keeps everything any result borrows.

New builtin:

```go
lo, hi := split(v, i) // v view[T] or mutview[T]; lo = v[:i], hi = v[i:]
```

`split` consumes (reborrows) `v` and returns two non-overlapping views of
the same kind; it panics unless `0 <= i <= len(v)`. With a `mutview`
both halves can be written while both are live:

```go
k := len(s) / 2 // before the mutable borrow: split(mut(s[:]), len(s)/2) reads s while it is mutably borrowed
lo, hi := split(mut(s[:]), k)
lo[0], hi[0] = hi[0], lo[0]
```

## Function values, closures, interface methods

Function types (`func(ref[S]) ref[int]`), function literals and interface
methods may now return references. Their lifetimes are always elided: the
result borrows from all reference arguments (and, for closures and
interface methods, from the closure / receiver). Named functions with
lifetime parameters cannot be used as function values (the elided type
would lose stores through `mut` parameters); methods returning references
still cannot be method values.

Calling a closure is an exclusive use of it, and the result keeps that
use: two results of the same closure cannot be held at once. Calling a
borrowing closure *parameter* (`func`, not `*func`) borrows the closure's
captures, which live in the caller, so the result can be returned, like a
reborrow through a `mut[T]` parameter; at the call site the result keeps
the closure argument exclusively borrowed:

```go
func call(f func(ref[int]) ref[int], p ref[int]) ref[int] { return f(p) } // ok
func owned(f *func() ref[int]) ref[int] { return f() } // error[lifetime]: f's environment is owned here
```

## Analysis model (implementation)

* Every local whose type carries references (references, borrowing
  structs, tuples of them) holds a set of loans; for a reference to a
  borrowing value it additionally tracks the *inner* loans of the value it
  points to. Lifetime names never reach the IR; the borrow checker reads
  them from callee signatures at call sites.
* Each parameter starts with *origin* pseudo-loans (one per named
  lifetime, one per elided position), which flow like loans and never
  conflict; returns and stores behind parameters are checked against them.
* Storing a borrowing value through a place (`it.s = v`, `*p = x`, a call
  storing through a `mut` argument) adds its loans to every local the
  place may designate (a flow-insensitive points-to relation over
  reference locals).
* Precision is one loan set per local: the fields of a borrowing struct,
  and the results of one call, are not distinguished.

## Accepted examples

```go
func longest[a lifetime](x view[byte, a], y view[byte, a]) view[byte, a] {
	if len(x) >= len(y) {
		return x
	}
	return y
}

type Tokenizer[a lifetime] struct {
	src view[byte, a]
	pos int
}

func (t mut[Tokenizer[a]]) Next() (view[byte, a], bool) { ... }

func main() {
	src := []byte("let x = 1")
	t := Tokenizer{src: src[:]}
	tok1, _ := t.Next()
	tok2, _ := t.Next() // t advanced while tok1 is live
	fmt.Println(string(tok1), string(tok2))
}
```

## Rejected examples

```go
func bad[a lifetime](x ref[int, a], y ref[int]) ref[int, a] {
	return y // error[lifetime]: result has lifetime a, y does not carry it
}

var it Iter
{
	s := []int{1, 2}
	it = Iter{s: s[:]} // error[lifetime]: s does not live long enough
}
_ = it

func (h mut[Holder[a]]) Set(x ref[int]) { h.r = x } // error[lifetime]: x's lifetime is not a

t := Tokenizer{src: src[:]}
src[0] = 'x'          // error[borrow]: src is borrowed by t
t.Next()
```

## Compatibility impact

* Purely additive: every program accepted before M10 is accepted with the
  same meaning (elided lifetimes keep the old conservative rule).
* Go code with pointer fields in structs maps to borrowing structs when
  the pointer is non-owning; the M14 translator will need lifetime
  inference to produce the annotations.

## Unresolved questions

* References inside slices, maps, boxes or owned interfaces (`[]ref[T, a]`).
* Outlives constraints between lifetimes (`b: a`) and lifetime
  subtyping beyond "same name".
* Explicit lifetimes in function types and interface methods.
* Per-field precision (two lifetimes in one struct are tracked together).
* Borrowing two map entries mutably at once (needs an entry API).
