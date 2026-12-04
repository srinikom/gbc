//go:build gbc

package main

// Type errors for method values (docs/design/0006-method-values.md).

type Counter struct{ N int }

func (c mut[Counter]) Inc()        { c.N++ }
func (c mut[Counter]) Drop()       {}
func (c ref[Counter]) P() ref[int] { return &c.N }

type Log struct{ Lines []string }

func (l mut[Log]) Write(s string) { l.Lines = append(l.Lines, s) }

func ownedFromRef(r ref[Log]) {
	w := &r.Write // ERROR mutability "cannot use mutating method Log.Write as a value through a shared reference r"
	_ = w
}

type S struct{ name string }

func (s S) Hello() {}

type Shape interface{ Scale(mut, f float64) }

func f(r ref[Counter], s ref[Shape]) {
	g := r.Inc   // ERROR mutability "cannot use mutating method Counter.Inc as a value through a shared reference r"
	h := s.Scale // ERROR mutability "cannot use mutating method Shape.Scale as a value through a shared reference s"
	_, _ = g, h
}

func main() {
	x := S{}
	h := x.Hello // ERROR type "receiver of non-copyable type S is taken by value"
	c := Counter{}
	d := c.Drop           // ERROR type "Drop cannot be used as a value"
	p := c.P              // ERROR unsupported "method Counter.P returns a reference"
	m := Counter.Inc      // ERROR unsupported "method expression"
	var o *func() = c.Inc // ERROR type "write &c.Inc for an owning method value"
	_, _, _, _, _ = h, d, p, m, o
}
