//go:build gbc

package main

// Method values (docs/design/0006-method-values.md): x.M borrows the
// receiver (exclusively for mut receivers), &x.M owns it. Built with the
// leak check.

import "fmt"

type Counter struct{ N int }

func (c mut[Counter]) Inc()      { c.N++ }
func (c mut[Counter]) Add(k int) { c.N += k }
func (c ref[Counter]) Get() int  { return c.N }
func (c Counter) Double() int    { return c.N * 2 }

type Log struct {
	Lines []string
}

func (l mut[Log]) Write(s string) { l.Lines = append(l.Lines, s) }
func (l mut[Log]) Drop()          { fmt.Println("drop log", len(l.Lines)) }

type Shape interface {
	Area() float64
	Scale(mut, f float64)
}
type Sq struct{ S float64 }

func (s ref[Sq]) Area() float64   { return s.S * s.S }
func (s mut[Sq]) Scale(f float64) { s.S *= f }

type Button struct {
	Label   string
	OnClick *func()
}

func twice(f func()) { f(); f() }
func each(xs view[int], f func(int)) {
	for _, x := range xs {
		f(x)
	}
}
func eval(f func() float64) float64 { return f() }

func main() {
	c := Counter{}
	twice(c.Inc)
	each([]int{1, 2, 3}[:], c.Add)
	get := c.Get
	fmt.Println(get(), c.N, c.Double())
	d := c.Double
	fmt.Println(d())

	lg := Log{}
	w := lg.Write
	w("a")
	w("b")
	fmt.Println(lg.Lines)

	inc := &c.Inc // owning: a copy of c
	inc()
	inc()
	fmt.Println(c.N)

	l2 := Log{}
	writer := &l2.Write // l2 moves into the closure
	writer("x")
	clicks := Counter{}
	b := Button{Label: "+", OnClick: &clicks.Inc} // stored like any *func
	b.OnClick()
	fmt.Println(b.Label, clicks.N) // the button's copy counted, not clicks
	writer = &lg.Write             // reassignment destroys the old closure (and its Log)
	writer("c")

	var s Shape = &Sq{2}
	area := s.Area
	fmt.Println(area(), eval(s.Area))
	scale := s.Scale
	scale(3)
	fmt.Println(s.Area())
	sq := Sq{1}
	var r mut[Shape] = mut(sq)
	rs := r.Scale
	rs(5)
	fmt.Println(sq.S)
	owned := &s.Area // s moves in
	fmt.Println(owned())
	cs := []Counter{{1}, {2}}
	g := cs[1].Get
	fmt.Println(g())
	scaled := []float64{}
	for i := 1; i <= 3; i++ {
		q := Sq{float64(i)}
		grow := q.Scale // a fresh borrow each iteration
		grow(2)
		scaled = append(scaled, q.Area())
	}
	fmt.Println(scaled)
	fmt.Println("end")
}
