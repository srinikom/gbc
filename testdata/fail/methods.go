package main

type Counter struct {
	N    int
	Hist []int
}

func (c *Counter) Inc() { c.N++ }

//gbc:result borrows(c)
func (c *Counter) Peek() *int { return &c.N }

func main() {
	c := Counter{}
	p := c.Peek()
	c.Inc() // ERROR borrow "cannot borrow c as mutable because it is also borrowed as shared"
	println(*p)
	h := &c.Hist
	c.Hist = append(c.Hist, 1) // ERROR borrow "cannot assign to c.Hist because it is borrowed"
	println(len(*h))
}
