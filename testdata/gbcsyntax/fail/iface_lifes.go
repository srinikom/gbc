//go:build gbc

package main

// Interface values carrying a lifetime
// (docs/design/0052-owning-struct-fields.md decision 6): an I[a] holds
// its dynamic value's loans. Its buffer stays borrowed while it lives
// and until it is destroyed (its dynamic type may have a Drop), it
// cannot outlive the buffer, and a type assertion lends the struct no
// longer than a. Type errors are in iface_lifes_types.go.

type Reader interface {
	Left() int
}

type Cur[a lifetime] struct {
	src view[byte, a]
	pos int
}

func (c ref[Cur[a]]) Left() int { return len(c.src) - c.pos }

type Holder[a lifetime] struct {
	r Reader[a]
}

func open[a lifetime](b view[byte, a]) Reader[a] { return &Cur[a]{src: b} }

func bufWritten() int {
	buf := []byte{1, 2}
	r := open(buf[:])
	buf[0] = 5 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	return r.Left()
}

// destroying r at the end of its scope may use buf
func bufMovedBeforeDrop() int {
	buf := []byte{1, 2}
	r := open(buf[:])
	n := r.Left()
	other := buf // ERROR borrow "cannot move out of buf because it is borrowed"
	return n + len(other)
}

func outlives() Reader[_] {
	buf := []byte{1, 2}
	return open(buf[:]) // ERROR lifetime "cannot return a reference to local variable buf"
}

// a lifetime cannot be lengthened
func widen[a, b lifetime](r Reader[a]) Reader[b] {
	return r // ERROR lifetime "cannot return a value borrowing from lifetime a: the result type only allows lifetime b"
}

func storeOther[a, b lifetime](h mut[Holder[a]], r Reader[b]) {
	h.r = r // ERROR lifetime "cannot store a value borrowing from lifetime b behind parameter h"
}

func fieldOutlives() int {
	var h Holder
	{
		buf := []byte{1}
		h = Holder{r: open(buf[:])} // ERROR lifetime "buf does not live long enough"
	}
	return h.r.Left()
}

// a type assertion lends Cur[a, ...]: not a longer lifetime
func assertLonger[a, b lifetime](r ref[Reader[a]]) view[byte, b] {
	c := r.(*Cur)
	return c.src // ERROR lifetime "cannot return a value borrowing from lifetime a: the result type only allows lifetime b"
}

// the lent struct borrows the interface value
func assertOutlivesValue() int {
	buf := []byte{1, 2, 3}
	r := open(buf[:])
	c := r.(*Cur)
	r = open(buf[1:]) // ERROR borrow "cannot assign to r because it is borrowed"
	return c.pos + r.Left()
}

// a moved interface value
func moved(b view[byte]) int {
	r := open(b)
	s := r
	return r.Left() + s.Left() // ERROR move "use of moved value: r"
}

func main() {}
