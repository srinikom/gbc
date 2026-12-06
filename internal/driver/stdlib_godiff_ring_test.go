package driver_test

import "testing"

// TestStdDifferentialRing: container/ring (M74 T3,
// docs/design/0067-linked-containers.md decision 9): Go programs over
// Go's API translated to GBC's owning ring with a cursor: New (and
// n <= 0), Next, Prev, Move (negative, past the length), Value read,
// written through and assigned, Len, Do with a callback, Link of two
// rings and of a nil ring, Unlink (n <= 0, of all but one element,
// wrapping past the length), the zero Ring, nil comparisons. Output
// equal to Go's. (Unlink of a multiple of the length returns the nil
// ring in GBC and r.Next() in Go: docs/limitations.md.)
func TestStdDifferentialRing(t *testing.T) {
	goDiffRun(t, ringProg)
}

const ringProg = `package main

import (
	"container/ring"
	"fmt"
)

type point struct{ x, y int }

func show(name string, r *ring.Ring) {
	fmt.Print(name, ":")
	r.Do(func(p any) {
		fmt.Print(" ", p)
	})
	fmt.Println(" len", r.Len())
}

func fill(n, base int) *ring.Ring {
	r := ring.New(n)
	for i := 0; i < n; i++ {
		r.Value = base + i
		r = r.Next()
	}
	return r
}

func main() {
	r := fill(5, 0)
	show("r", r)
	r = r.Move(2)
	show("moved 2", r)
	r = r.Move(-3)
	show("moved -3", r)
	r = r.Move(7)
	show("moved 7", r)
	r = r.Prev()
	fmt.Println(r.Value)

	sum := 0
	r.Do(func(p any) {
		sum += p.(int)
	})
	fmt.Println("sum", sum)

	s := fill(3, 100)
	rs := r.Link(s)
	show("linked", rs)

	u := rs.Unlink(2)
	show("unlinked", u)
	show("rest", rs)
	none := rs.Unlink(0)
	fmt.Println(none == nil, none.Len())

	empty := ring.New(0)
	fmt.Println(empty == nil, empty.Len())
	show("empty", empty)

	var z ring.Ring
	fmt.Println(z.Len(), z.Value)
	z.Value = "zero"
	show("zero", &z)

	p := ring.New(2)
	p.Value = &point{1, 2}
	p.Value.(*point).x = 10
	fmt.Println(p.Value.(*point).x, p.Value.(*point).y)
	p = p.Next()
	p.Value = point{3, 4}
	show("points", p)

	big := fill(6, 10)
	rest := big.Unlink(5)
	show("all but one", rest)
	show("left", big)
	big = big.Link(nil)
	show("link nil", big)
	big = big.Link(rest)
	show("relinked", big)
	back := big.Unlink(8)
	show("unlink wraps", back)
	show("after wrap", big)

	one := ring.New(1)
	one.Value = "solo"
	one = one.Next()
	show("one", one)
	fmt.Println(one.Unlink(0) == nil, one.Len())
}
`
