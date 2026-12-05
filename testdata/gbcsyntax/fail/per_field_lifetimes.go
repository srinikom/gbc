//go:build gbc

package main

// Per-field lifetimes (docs/design/0049-per-field-lifetimes.md): each
// position of a borrowing struct with two lifetimes is checked on its
// own, in results, in stores behind mut parameters, and at call sites.

type Pair[a, b lifetime] struct {
	k view[byte, a]
	v view[byte, b]
}

func (p ref[Pair[a, b]]) K() view[byte, a] { return p.k }

func (p ref[Pair[a, b]]) V() view[byte, b] { return p.v }

func (p mut[Pair[a, a]]) Swap() { p.k, p.v = p.v, p.k }

// ---- callee side ----

func (p ref[Pair[a, b]]) wrongField() view[byte, b] {
	return p.k // ERROR lifetime "cannot return a value borrowing from lifetime a: the result type only allows lifetime b"
}

func swap[a, b lifetime](p Pair[a, b]) Pair[a, b] {
	return Pair[a, b]{k: p.v, v: p.k} // ERROR lifetime "cannot return a value borrowing from lifetime b where the result type Pair[a, b] has lifetime a"
}

func exchanged[a, b lifetime](p Pair[a, b]) Pair[b, a] {
	var q Pair[b, a] = p
	return q // ERROR lifetime "cannot return a value borrowing from lifetime a where the result type Pair[b, a] has lifetime b"
}

func (p mut[Pair[a, b]]) cross() {
	p.k = p.v // ERROR lifetime "cannot store a value borrowing from lifetime b behind parameter p"
}

func setK[a, b lifetime](p mut[Pair[a, b]], x view[byte, b]) {
	p.k = x // ERROR lifetime "cannot store a value borrowing from lifetime b behind parameter p"
}

// elided positions are distinct: the callee cannot move data between them
func (p mut[Pair]) shuffle() {
	p.k = p.v // ERROR lifetime "cannot store a value borrowing from the data behind parameter p behind parameter p"
}

// Outer nests a pair with its lifetimes exchanged.
type Outer[a, b lifetime] struct {
	p Pair[b, a]
	x view[byte, a]
}

// a store through a reference to the nested pair lands in its positions
func (o mut[Outer[a, b]]) viaRef(x view[byte, a], y view[byte, b]) {
	r := mut(o.p)
	r.k = y
	r.v = x
	r.k = x // ERROR lifetime "cannot store a value borrowing from lifetime a behind parameter o"
}

func (o mut[Outer[a, b]]) PRef() mut[Pair[b, a]] { return mut(o.p) }

// a store through a reference the checker cannot attribute to one
// position must be allowed in every position
func (o mut[Outer[a, b]]) viaCall(y view[byte, b]) {
	r := o.PRef()
	r.k = y // ERROR lifetime "cannot store a value borrowing from lifetime b behind parameter o"
}

// ---- caller side ----

func valueStillBorrowed() {
	keys := []byte("k")
	var p Pair
	{
		vals := []byte("v")
		p = Pair{k: keys[:], v: vals[:]} // ERROR lifetime "vals does not live long enough"
	}
	println(len(p.V()))
}

func valueOfKey() {
	keys := []byte("k")
	vals := []byte("v")
	p := Pair{k: keys[:], v: vals[:]}
	k := p.K()
	keys[0] = 'x' // ERROR borrow "cannot assign to keys[_] because it is borrowed"
	vals[0] = 'y' // the pair is no longer used and k borrows keys only
	println(len(k))
}

// a closure calling a method that exchanges two positions: callers of
// the closure cannot see the exchange, so the closure body rejects it
func viaClosure() {
	x := []byte("x")
	q := Pair{k: x[:], v: x[:]}
	f := func() { q.Swap() } // ERROR lifetime "cannot store a value borrowing from the data behind captured variable q behind captured variable q"
	f()
}

func main() {}
