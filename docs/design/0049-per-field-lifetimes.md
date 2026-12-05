# 0049 — Per-field lifetimes in borrowing structs

Status: accepted (delegated by the human, 2026-12-05); implemented
(M55: decisions 1-6 and 8 in T1, decision 7 in T2). Amends 0008
(unresolved question "per-field precision"; analysis model "one loan
set per local") and 0025 (unresolved question "per-field lifetimes";
decision 1 "all borrowing fields share the one lifetime `a`"). Plan:
M55-per-field-lifetimes.

## Motivation

A borrowing struct may declare several lifetimes (`type Pair[a, b
lifetime]`), but the borrow checker keeps one loan set per local, so a
value of `Pair[a, b]` lends everything it holds through every field. In
GBC syntax

```go
func (p ref[Pair[a, b]]) K() view[byte, a] { return p.k }
```

is rejected ("cannot return a value borrowing from lifetime b"), and at
a call site the key read from a pair keeps the value's buffer borrowed
too. Two lifetimes therefore give nothing over one, and Go input has no
form for them (M53 P4 was deferred to this plan for that reason).

## Decisions

1. **One loan set per lifetime parameter.** A value of a borrowing struct
   with k lifetime parameters (k >= 2) holds k loan sets, one per
   parameter position. A field whose type names parameter i (`view[T,
   b]`) holds, and lends, set i only. A field of borrowing type
   `M[x, y]` holds M's sets mapped to the positions of x and y (two
   positions with the same name share a set). A reference to such a
   struct (`ref[Pair[a, b]]`, `mut[Pair[a, b]]`) holds its own set (what
   keeps the reference valid; it includes everything the pointee holds)
   and k inner sets. Every other type keeps one set (references,
   single-lifetime structs, tuples: the results of one call are still
   one value). Sets are by **position**, not by name: copying a
   `Pair[a, b]` into a `Pair[b, a]` variable copies set 0 into set 0
   (lifetime names only matter in signatures).
2. **Moves, copies and reborrows of the whole struct** carry every set
   to the same position. `r := &pair` borrows `pair` (the reference's
   own set is the union of pair's sets plus the new loan) and its inner
   sets are pair's sets. A field read or a reborrow of a field (`p.k`,
   `&p.k[0]`, `p.k[i:]`) uses the field's set only. Anything the checker
   cannot attribute to a position (an index, a tuple field, a call
   result of elided type) uses the union, which is the pre-0049 rule.
3. **Assigning a field** adds the value's loans to that field's set
   only (a weak update, as before): `p.k = p.v` puts the value's loans
   into set a, so a later read of `p.k` keeps them.
4. **Signatures, results.** A result of type `Pair[a, b]` holds, in
   position i, the loans of the arguments that carry the lifetime of
   position i; an argument that is itself a `Pair[..]` or a reference
   to one contributes only its positions with that lifetime. The callee
   is checked per position: "cannot return a value borrowing from
   lifetime b where the result type Pair[a, b] has lifetime a". A
   result with elided lifetimes keeps borrowing from all arguments, in
   every position.
5. **Signatures, stores through `mut`.** A parameter `p mut[Pair[a,
   b]]` lets the callee store into position i data of the arguments
   carrying position i's lifetime; the caller adds exactly those loans
   to that position. The callee is checked per position: storing into
   `p.k` data of lifetime b is "cannot store a value borrowing from
   lifetime b behind parameter p: its type does not allow that
   lifetime". Positions with the same lifetime (`mut[Pair[a, a]]`) may
   exchange data, so after the call the caller merges their sets.
   Positions with elided lifetimes (`mut[Pair]`) are each distinct: the
   callee may not move data between them (before 0049 it could, since
   all positions were one set). A store the callee cannot attribute to a
   position (through a reference derived by an index or a call) must be
   allowed in every position it may reach.
6. **No outlives bounds.** A receiver `ref[Pair[a, b]]` introduces `a`
   and `b` from its type as before; nothing relates them, and inference
   from field types is enough (0008's "no outlives constraints" stays).
7. **Go input** (0025 decision 1 amended): `//gbc:borrows k v` names
   the struct's lifetimes and `//gbc:lifetime k` on each borrowing field
   picks one; the struct lowers to `type Pair[k, v lifetime]`. Without
   names a struct keeps the one lifetime `a`. A constructor parameter
   stored into a field, and a method result that is data of fields with
   one lifetime, take that lifetime; a result that is data of fields
   with different lifetimes keeps the elided result (it borrows the
   receiver). Rejected, with deterministic diagnostics: one name only
   (`//gbc:borrows k`), a repeated name, a name that is not an
   identifier, `//gbc:lifetime` outside a struct with named lifetimes,
   an unknown name, `//gbc:lifetime` on a field that does not borrow, a
   borrowing field without `//gbc:lifetime`, and a lifetime named like a
   constructor parameter.
8. **Opaque calls** (added in T1). A call through an interface, a
   method value or a closure gives the caller no signature to merge
   positions by (decision 5). A method whose receiver names one lifetime
   in two positions (`mut[Pair[a, a]]`) therefore cannot satisfy an
   interface method ("method Swap's receiver mut[Pair[a, a]] names one
   lifetime twice, which an interface call cannot express") or be a
   method value; a closure that calls it on a captured variable is
   rejected in its body, where the captured variable's positions are
   distinct (decision 5's elided rule). Receivers with distinct
   lifetimes are unaffected: their methods cannot move data between
   positions, and interface methods cannot store new data (their
   parameters cannot name lifetimes, 0008).

## Accepted examples

GBC syntax:

```go
//go:build gbc

type Pair[a, b lifetime] struct {
	k view[byte, a]
	v view[byte, b]
}

func (p ref[Pair[a, b]]) K() view[byte, a] { return p.k }

func (p mut[Pair[a, b]]) SetV(v view[byte, b]) { p.v = v }

func main() {
	keys := []byte("name")
	var k view[byte]
	{
		vals := []byte("gbc")
		p := Pair{k: keys[:], v: vals[:]}
		k = p.K() // borrows keys only
	} // vals destroyed: k does not borrow it
	fmt.Println(string(k))
}
```

Go input:

```go
//gbc:borrows k v
type Pair struct {
	key []byte //gbc:lifetime k
	val []byte //gbc:lifetime v
}

func NewPair(key, val []byte) *Pair { return &Pair{key: key, val: val} }

func (p *Pair) Key() []byte { return p.key[:] }

func main() {
	keys := []byte("name")
	vals := []byte("gbc")
	p := NewPair(keys, vals)
	k := p.Key()  // borrows keys only
	vals[0] = 'G' // p is no longer used: allowed
	fmt.Println(string(k), string(vals))
}
// gbc translate -emit-gbc:
// type Pair[k, v lifetime] struct { key view[byte, k]; val view[byte, v] }
// func NewPair[k, v lifetime](key view[byte, k], val view[byte, v]) Pair[k, v]
// func (p ref[Pair[k, v]]) Key() view[byte, k]
```

## Rejected examples

```go
//go:build gbc

func swap[a, b lifetime](p Pair[a, b]) Pair[a, b] {
	return Pair[a, b]{k: p.v, v: p.k} // error[lifetime]: cannot return a value borrowing from lifetime b where the result type Pair[a, b] has lifetime a
}

func (p mut[Pair[a, b]]) Cross() {
	p.k = p.v // error[lifetime]: cannot store a value borrowing from lifetime b behind parameter p
}

func (p mut[Pair]) Shuffle() {
	p.k = p.v // error[lifetime]: cannot store a value borrowing from the data behind parameter p behind parameter p (elided positions are distinct)
}

func caller() {
	keys := []byte("k")
	var p Pair
	{
		vals := []byte("v")
		p = Pair{k: keys[:], v: vals[:]} // error[lifetime]: vals does not live long enough
	}
	fmt.Println(string(p.v)) // the value's set is still used
}

type Swapper interface{ Swap(mut) }

func (p mut[Pair[a, a]]) Swap() { p.k, p.v = p.v, p.k }

func opaque(q mut[Pair]) {
	var s mut[Swapper] = q // error[type]: ... method Swap's receiver mut[Pair[a, a]] names one lifetime twice, which an interface call cannot express
}
```

And the use-after-free neighbours the precision must keep rejecting
(`testdata/gbcsyntax/fail/adversarial_gbc.go`,
`testdata/fail/adversarial.go`): a field assigned from another
lifetime's field, then read after the other buffer is gone; a whole
struct moved or reborrowed, then the moved-from value's other field's
buffer destroyed while the copy is used; a copy into a variable whose
lifetimes are exchanged; a method on `mut[Pair[a, a]]` exchanging the
fields; a store through a reference to a nested pair; a store through a
call.

## Ownership invariants

* Each set over-approximates the loans the data at its position may
  hold: every write either targets a known position or adds to all
  positions it may reach, so precision never drops a loan.
* The union of a value's sets is its pre-0049 single set: every check
  that does not ask for a position (conflicts, liveness, `Drop` as a
  use, interface borrows, goroutine and defer captures) is unchanged.
* Callee and caller agree per position: a callee may only put data of
  position i's lifetime into position i (results and stores through
  `mut`), and the caller's precision comes only from signatures.

## Compatibility impact

* Programs accepted before stay accepted, except, for structs with two
  or more lifetimes: a method on `mut[S]` with elided lifetimes that
  moves data between two positions; a store through a reference derived
  from such a parameter by a call, which the checker cannot attribute to
  one position; a method on `mut[S[a, a]]` used through an interface or
  as a method value, or called by a closure on a captured variable. No
  fixture, library or corpus program has any of them (no struct in the
  tree had two lifetimes).
* Single-lifetime structs, references and tuples are tracked exactly as
  before.
* Go input gains `//gbc:lifetime`, and `//gbc:borrows` accepts names;
  `//gbc:borrows` without names is unchanged.

## Unresolved questions

* Tuples and the several results of one call are still one value
  (0008); a function returning `(view[byte, a], view[byte, b])` lends
  both from either.
* Outlives constraints (`b: a`) and lifetime subtyping stay out of scope.
* Generic borrowing structs in Go input (`//gbc:borrows` on generic
  types) are still not translated (limitations).
* A call through an interface or closure could merge the positions of
  the borrowed value instead of rejecting `mut[S[a, a]]` receivers there
  (decision 8); not needed by any program so far.

## Implementation notes (M55 T1)

* `internal/borrow/slots.go`: a local of a struct type with k >= 2
  lifetime parameters, or a reference to one, gets k extra loan-state
  entries after the 2n whole sets; the whole set stays the union of the
  positions, so conflict, liveness and drop checks read it unchanged.
  `slotMap` follows a place's field projections through borrowing
  structs (mapping nested `M[x, y]` fields to the outer positions) and
  collapses to "all positions" at an index, a tuple field or a
  dereference other than the leading one.
* Field reads (`valueLoans` of a projected place), reborrows (`Ref`'s
  inner sets), copies (`Use`), struct literals (`Aggregate`) and call
  results are per position; a store through a reference uses the
  points-to edge's position map (`ptsTarget.smap`, identity for a copied
  reference, the field's positions for `&o.p`, all positions otherwise).
* Callee: parameters' origins per position (one per named lifetime, a
  distinct one per elided position); `checkReturn` checks each position
  of a `S[a, b]` result, `checkStores` the intersection of the allowed
  origins of the positions a store may reach.
* Caller: `sigEff` records flows per result position and per pointee
  position of a `mut` argument (an argument contributes only its
  positions with the lifetime), and the merges of positions sharing a
  lifetime.
* Fixtures: `testdata/gbcsyntax/run/per_field_lifetimes.go`,
  `testdata/gbcsyntax/fail/per_field_lifetimes.go`,
  `per_field_lifetimes_types.go`, and the per-field section of
  `adversarial_gbc.go`.

## Implementation notes (M55 T2)

* The translator side is the M53 draft adapted
  (`internal/directive/validate.go`: names on `//gbc:borrows`,
  `//gbc:lifetime`; `internal/translate/borrowsdir.go`:
  `planFieldLifes`, lifetime declarations of structs and constructors;
  `lifetimes.go`: field and result lifetimes). An unknown name in
  `//gbc:lifetime` is reported once (the field then counts as named).
* Met while writing the fixtures, not changed: a field assigned from
  another field in Go (`e.key = e.val`) is rejected by the translator
  ("both owns and borrows its slice"); a function returning the key of
  a local entry (`//gbc:result borrows(keys)` with `return e.Key()`) is
  rejected ("e.Key() is not data of keys"); and, as for every borrowing
  struct, a slice variable declared before a borrow is assigned to it
  has no Go form. The GBC-syntax fixtures cover the checker side of
  these.

## Amendment (2026-12-05, delegated): boxes (M68, 0052)

A box of a borrowing struct, `*S[a, b]` (0052 decision 5), holds the
struct's loan sets by position, like the struct itself: decision 1's
"every other type keeps one set" does not apply to it, and a field read
through the box uses the field's position.
