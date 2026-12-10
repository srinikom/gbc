// gocompat

package main

// Argument lending rules added for image/draw (M82 T2): a by-value
// argument reading a variable an earlier argument lends mutably is
// evaluated before the call (f(c, c.Get()), f(cs[i], cs[i].Get())); the variable of a type
// switch case with an interface type is passed on as the borrow it is;
// nil and nil elements passed to a borrowed interface parameter (the
// shape of draw.DrawMask's mask), which the callee compares with nil.

import "fmt"

type counter struct{ n int }

func (c *counter) Get() int { return c.n }

func add(c *counter, n int, why string) { c.n += n + len(why) }

type shape interface{ Area() int }

type namer interface{ Name() string }

type sq struct{ s int }

func (q sq) Area() int    { return q.s * q.s }
func (q sq) Name() string { return fmt.Sprint("sq", q.s) }

type dot struct{}

func (dot) Area() int { return 0 }

func describe(n namer) string { return "named " + n.Name() }

func show(s shape) string {
	switch v := s.(type) {
	case namer:
		return describe(v)
	}
	return fmt.Sprint("area ", s.Area())
}

//gbc:param s=ref
func area(s shape) int {
	if s == nil {
		return -1
	}
	return s.Area()
}

func main() {
	c := &counter{n: 1}
	add(c, c.Get(), "x")
	add(c, c.Get()*2, "")
	fmt.Println(c.n)
	cs := []*counter{{n: 2}, {n: 3}}
	for i := range cs {
		add(cs[i], cs[i].Get(), "ab")
	}
	fmt.Println(cs[0].n, cs[1].n)
	fmt.Println(show(sq{3}), show(dot{}))
	shapes := []shape{sq{2}, nil, dot{}}
	for i := range shapes {
		fmt.Println(area(shapes[i]))
	}
	fmt.Println(area(nil))
}
