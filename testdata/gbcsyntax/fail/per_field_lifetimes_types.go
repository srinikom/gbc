//go:build gbc

package main

// Type errors for per-field lifetimes
// (docs/design/0049-per-field-lifetimes.md): a method whose receiver
// names one lifetime in two positions may exchange their data, which
// only a direct call tells the borrow checker; it cannot satisfy an
// interface method or be a method value.

type Pair[a, b lifetime] struct {
	k view[byte, a]
	v view[byte, b]
}

func (p mut[Pair[a, a]]) Swap() { p.k, p.v = p.v, p.k }

func (p mut[Pair[a, b]]) Clear() { p.k = p.k[:0] }

type Swapper interface{ Swap(mut) }

type Clearer interface{ Clear(mut) }

func viaIface() {
	x := []byte("x")
	q := Pair{k: x[:], v: x[:]}
	var c mut[Clearer] = mut(q) // distinct lifetimes: allowed
	c.Clear()
	var s mut[Swapper] = mut(q) // ERROR type "method Swap's receiver mut[Pair[a, a]] names one lifetime twice, which an interface call cannot express"
	s.Swap()
}

func viaMethodValue() {
	x := []byte("x")
	q := Pair{k: x[:], v: x[:]}
	f := q.Swap // ERROR unsupported "method Pair.Swap's receiver mut[Pair[a, a]] names one lifetime twice and cannot be used as a function value"
	f()
}

func main() {}
