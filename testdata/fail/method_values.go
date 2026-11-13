package main

import "fmt"

// Errors for method values (docs/design/0006-method-values.md).

type Counter struct{ N int }

func (c mut[Counter]) Inc()        { c.N++ }
func (c ref[Counter]) Get() int    { return c.N }
func (c mut[Counter]) Drop()       {}
func (c ref[Counter]) P() ref[int] { return &c.N }

type Log struct{ Lines []string }

func (l mut[Log]) Write(s string) { l.Lines = append(l.Lines, s) }

type S struct{ name string }

func (s S) Hello() {}

type Shape interface{ Scale(mut, f float64) }

func newCounter() Counter { return Counter{} }

func writeWhileCaptured() {
	c := Counter{}
	inc := c.Inc
	c.N = 5 // ERROR borrow "cannot assign to c.N because it is borrowed"
	inc()
}

func mutateWhileShared() {
	c := Counter{}
	get := c.Get
	c.Inc() // ERROR borrow "cannot borrow c as mutable because it is also borrowed as shared"
	fmt.Println(get())
}

func outlivesReceiver() {
	var f func()
	{
		d := Counter{}
		f = d.Inc // ERROR lifetime "d does not live long enough"
	}
	f()
}

func useAfterOwned() {
	lg := Log{}
	w := &lg.Write
	fmt.Println(lg.Lines) // ERROR move "use of moved value: lg"
	w("x")
}

func temporaryReceiver() {
	t := newCounter().Get // ERROR lifetime "temporary value dropped while borrowed"
	fmt.Println(t())
}

func elementWhileGrowing() {
	cs := []Counter{{1}}
	ci := cs[0].Inc
	cs = append(cs, Counter{}) // ERROR borrow "cannot assign to cs because it is borrowed"
	ci()
}

func ifaceReassigned() {
	var s Shape
	sc := s.Scale
	s = nil // ERROR borrow "cannot assign to s because it is borrowed"
	sc(2)
}

func ownedMoveOutOfRef(r mut[Log]) *func(string) {
	return &r.Write // ERROR move "cannot move out of *r, which is behind a reference"
}

func main() {}
