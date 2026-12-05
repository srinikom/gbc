//go:build gbc

package main

// Interface values carrying a lifetime
// (docs/design/0052-owning-struct-fields.md decision 6): I[a] is allowed
// where a borrowing struct is and nowhere else, and never converts to a
// lifetime-free interface. Type errors (the borrow checker's cases are
// in iface_lifes.go).

type Reader interface {
	Left() int
}

type Cur[a lifetime] struct {
	src view[byte, a]
	pos int
}

func (c ref[Cur[a]]) Left() int { return len(c.src) - c.pos }

func open[a lifetime](b view[byte, a]) Reader[a] { return &Cur[a]{src: b} }

type Plain struct {
	r Reader[_] // ERROR unsupported "cannot be stored in a struct field"
}

type Outer[a lifetime] struct {
	r Reader[_] // ERROR type "field of interface type Reader[_] must name one of Outer's lifetimes (e.g. Reader[a])"
}

type Twice[a lifetime] struct {
	r Reader[a, a] // ERROR type "interface Reader takes one lifetime: Reader[a]"
}

var g Reader[_] // ERROR lifetime "package-level variable g cannot hold a borrow"

func toPlain(b view[byte]) Reader {
	r := open(b)
	return r // ERROR lifetime "cannot convert r (type Reader[a]) to Reader in return statement: its value borrows for a"
}

func containers(b view[byte], ch chan Reader) {
	var x Reader = open(b)    // ERROR lifetime "cannot convert open(...) (type Reader[a]) to Reader in variable declaration: its value borrows for a"
	var y any = open(b)       // ERROR lifetime "cannot convert open(...) (type Reader[a]) to any in variable declaration: its value borrows for a"
	e := any(open(b))         // ERROR lifetime "cannot convert open(...) (type Reader[a]) to any in conversion: its value borrows for a"
	xs := []Reader[_]{}       // ERROR unsupported "cannot be stored in a slice or array"
	m := map[int]Reader[_]{}  // ERROR unsupported "cannot be stored in a map"
	c := make(chan Reader[_]) // ERROR unsupported "cannot be stored in a channel"
	ch <- open(b)             // ERROR lifetime "cannot convert open(...) (type Reader[a]) to Reader in send: its value borrows for a"
	_, _, _, _, _, _ = x, y, e, xs, m, c
}

// a box of a borrowing struct needs an I[a]
func boxToPlain(b view[byte]) Reader {
	return &Cur{src: b} // ERROR lifetime "its value borrows, and an owned interface value cannot hold borrowed data (an interface value carrying a lifetime, Reader[a], can)"
}

func goroutine(b view[byte]) {
	r := open(b)
	go func() { _ = r.Left() }() // ERROR lifetime "owning closure cannot capture r (type Reader[a])"
}

func owning(b view[byte]) *func() int {
	r := open(b)
	return &func() int { return r.Left() } // ERROR lifetime "owning closure cannot capture r (type Reader[a])"
}

func keep[T any](x T) T { return x }

func typeArg(b view[byte]) {
	_ = keep(open(b))  // ERROR type "type arguments must be owned types"
	_ = clone(open(b)) // ERROR type "cannot clone value of interface type Reader[a]"
}

// a value (not a box) of a borrowing struct is not boxed implicitly
func valueToIface(b view[byte]) Reader[_] {
	return Cur{src: b} // ERROR type "an interface value owns its value, and Cur holds borrowed references"
}

func main() {}
