// Owning method values (M57, docs/design/0044-consuming-receivers.md
// decision 4): a method value that outlives its statement owns a copy of
// a Copy receiver bound by a pointer receiver, where Go's method value
// shares the variable. Rejected when the copy would be observed.
package main

import "fmt"

type Counter struct{ N int }

func (c *Counter) Inc()     { c.N++ }
func (c *Counter) Get() int { return c.N }

type Button struct{ OnClick func() }

type Getter struct{ Get func() int }

func sharedCounter() {
	c := Counter{}
	b := Button{OnClick: c.Inc} // CANNOT "c.Inc would be an owning method value with its own copy of c, where Go's method value shares c with the code after it (line 22), and one of them changes it"
	b.OnClick()
	fmt.Println(c.N)
}

func counterInLoop() []func() {
	var fs []func()
	c := Counter{}
	for i := 0; i < 2; i++ {
		fs = append(fs, c.Inc) // CANNOT "c.Inc would be an owning method value with its own copy of c in each iteration, where Go's method values share c and Inc changes it"
	}
	return fs
}

func writtenAfter() {
	c := Counter{}
	g := Getter{Get: c.Get} // CANNOT "c.Get would be an owning method value with its own copy of c, where Go's method value shares c with the code after it (line 37)"
	c.Inc()
	fmt.Println(g.Get())
}

// readOnly is accepted: nothing writes c, so the copy is not observed.
func readOnly() int {
	c := Counter{N: 3}
	g := Getter{Get: c.Get}
	return g.Get() + c.N
}

func main() {
	sharedCounter()
	fmt.Println(len(counterInLoop()), readOnly())
	writtenAfter()
}
