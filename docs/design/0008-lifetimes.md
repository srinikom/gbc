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

Since M53 user code is Go, and this syntax is the inferred form the
rules below are stated in. Go input gets a named lifetime from
inference (0025) or a directive (0040): `//gbc:result borrows(x)` names
the parameter a result borrows from, and a struct whose slice or pointer
fields store borrowed data is a borrowing struct (inferred, or
`//gbc:borrows`). `gbc translate` prints the signature:

```go
//gbc:result borrows(x)
func pick(x, y *S) *S { return x }
// gbc translate: func pick(x ref[S, a], y ref[S]) ref[S, a]
```

Writing lifetimes by hand is the escape-hatch dialect (a `//go:build
gbc` file), needed where no directive applies: lifetimes on generic
functions and types,
function types and interface methods returning references
(docs/limitations.md, "Go input cannot state these GBC constructs").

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
* A borrowing struct holds the loans of every reference stored in it,
  one set per lifetime parameter when it has several (0049: a field of
  lifetime `a` lends only what was stored for `a`). It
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
both halves can be written while both are live. Go input gets `split`
by inference from two adjacent halves defined by one statement (M53 P2,
0040):

```go
s := []int{1, 2, 3, 4}
k := len(s) / 2
lo, hi := s[:k], s[k:] // gbc translate -emit-gbc: lo, hi := split(mut(s[:]), k)
lo[0], hi[0] = hi[0], lo[0]
fmt.Println(s) // [3 2 1 4]
```

(In the dialect, `k` is computed first because `split(mut(s[:]),
len(s)/2)` reads `s` while it is mutably borrowed.)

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
//go:build gbc

func call(f func(ref[int]) ref[int], p ref[int]) ref[int] { return f(p) } // ok
func owned(f *func() ref[int]) ref[int] { return f() } // error[lifetime]: f's environment is owned here
```

(Escape-hatch dialect only: Go input cannot give a function type
borrowed parameters or results, docs/limitations.md.)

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
* Precision is one loan set per local, except that a borrowing struct
  with several lifetime parameters (and the pointee of a reference to
  one) holds one set per parameter (0049); the results of one call are
  not distinguished.

## Accepted examples

Go (since M53):

```go
//gbc:result borrows(x, y)
func longest(x, y []byte) []byte {
	if len(x) >= len(y) {
		return x
	}
	return y
}

type Tokenizer struct { // a borrowing struct: inferred from src[:] below
	src []byte
	pos int
}

func (t *Tokenizer) Next() ([]byte, bool) {
	for t.pos < len(t.src) && t.src[t.pos] == ' ' {
		t.pos++
	}
	start := t.pos
	for t.pos < len(t.src) && t.src[t.pos] != ' ' {
		t.pos++
	}
	return t.src[start:t.pos], start < t.pos
}

func main() {
	src := []byte("let x = 1")
	t := Tokenizer{src: src[:]}
	tok1, _ := t.Next()
	tok2, _ := t.Next() // t advanced while tok1 is live
	fmt.Println(string(tok1), string(tok2))
	fmt.Println(string(longest(tok1, tok2)))
}
```

`gbc run` prints `let x` and `let`. `gbc translate -emit-gbc` prints
the signatures of 0008's syntax:

```go
func longest[a lifetime](x view[byte, a], y view[byte, a]) view[byte, a]

type Tokenizer[a lifetime] struct {
	src view[byte, a]
	pos int
}

func (t mut[Tokenizer[a]]) Next() (view[byte, a], bool)
```

## Rejected examples

Go (`gbc check`; each in its own program):

```go
//gbc:result borrows(x)
func bad(x, y *int) *int {
	return y
}
// main.go:7:9: error[translate]: cannot translate: y is not data of x (//gbc:result borrows(x))

outer := []int{0}
it := Iter{s: outer[:]} // type Iter struct { s []int; i int }
{
	s := []int{1, 2}
	it = Iter{s: s[:]}
}
fmt.Println(it.i)
// main.go:15:16: error[translate]: cannot translate: s does not live long enough

t := Tokenizer{src: src[:]}
src[0] = 'x'
tok, _ := t.Next()
// main.go:19:11: error[translate]: cannot translate: cannot assign to src[_] because it is borrowed; a view or borrow of src[_] is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

A method storing a reference through its receiver has no Go form (a
method's lifetimes cannot be named by a directive); in the escape-hatch
dialect:

```go
//go:build gbc

func (h mut[Holder[a]]) Set(x ref[int]) { h.r = x } // error[lifetime]: x's lifetime is not a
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
* Per-field precision: resolved by 0049 (one loan set per lifetime
  parameter, M55); the results of one call are still one value.

## Amendment (2026-12-05, delegated): per-field lifetimes (0049)

A borrowing struct with several lifetimes is tracked per lifetime
parameter: `func (p ref[Pair[a, b]]) K() view[byte, a] { return p.k }`
is accepted and its result borrows only what the pair holds for `a`.
Results and stores behind `mut` parameters are checked per position
("cannot return a value borrowing from lifetime b where the result type
Pair[a, b] has lifetime a"); elided positions of a `mut[S]` pointee are
distinct; a method whose receiver names one lifetime twice
(`mut[Pair[a, a]]`) cannot satisfy an interface method or be a method
value. Details, examples and invariants:
[0049](0049-per-field-lifetimes.md).
* Borrowing two map entries mutably at once (needs an entry API).

## Amendment (2026-12-05, delegated): maybe-owned fields, boxes, interface values (M68, 0052)

"Borrowing structs ... cannot be stored in ... boxes, owned interfaces"
is relaxed by 0052: `*S[a]` boxes (decision 5) and `I[a]` interface
values (decision 6) may hold a borrowing struct and are allowed where
the struct is; lifetime-free containers still cannot hold either. A
borrowing struct may have `maybe[T, a]` / `mutmaybe[T, a]` fields
(decision 4b), owned or borrowed at run time.
