package main

import "fmt"

// Errors for method values (docs/design/0006-method-values.md). Owning
// method values and a method value of a temporary:
// gbcsyntax/fail/method_values_gbc.go.

type Counter struct{ N int }

func (c *Counter) Inc()     { c.N++ }
func (c *Counter) Get() int { return c.N }

//gbc:drop
func (c *Counter) Drop() {}

type Shape interface {
	//gbc:mut
	Scale(f float64)
}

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

func main() {}
