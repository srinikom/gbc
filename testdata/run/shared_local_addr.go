// gocompat
package main

// The address of a local of a shared type (docs/design/0073-borrowing-
// struct-shapes.md decision 6, B5, M97 T5): Go moves a local whose
// address is taken to the heap; a local of a //gbc:shared type is
// declared as an rc handle instead, &x clones the handle and every use
// goes through it, so writes through &x are seen through x as in Go.
// google/btree's Clone (prints 0 0 and then the generations), a local
// written through a pointer and read afterwards, var x T then &x, a
// handle per loop iteration. A Res with a destructor rides in each
// shared object; the counter is read before any is dropped (0: go run
// never calls Drop), and the leak check covers their destruction on normal
// return, early exit (findFirst) and panic (mustPositive).

import (
	"fmt"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

// btree's copy-on-write context

//gbc:shared
type context struct{ gen int }

type Tree struct {
	cow *context
	n   int
}

func New() *Tree { return &Tree{cow: &context{}} }

func (t *Tree) Clone() *Tree {
	c1, c2 := *t.cow, *t.cow
	out := *t
	t.cow = &c1
	out.cow = &c2
	return &out
}

// a counter written through its address

//gbc:shared
type counter struct {
	n   int
	res *Res
}

func bump(c *counter, k int) { c.n += k }

func written() int {
	c := counter{res: &Res{name: "c"}}
	bump(&c, 2)
	bump(&c, 3)
	return c.n // 5, as in Go
}

func zeroThenAddr() (int, int) {
	var c counter
	p := &c
	p.n = 7
	q := &c
	q.n++
	return c.n, p.n // 8 8
}

func perIteration() []int {
	var ps []*counter
	for i := 0; i < 3; i++ {
		c := counter{n: i, res: &Res{name: "it"}}
		ps = append(ps, &c)
	}
	ps[0].n = 10
	var out []int
	for _, p := range ps {
		out = append(out, p.n)
	}
	return out // [10 1 2]: each iteration's c is its own object
}

// findFirst returns early while handles are alive.
func findFirst(limit int) int {
	c := counter{res: &Res{name: "f"}}
	p := &c
	for i := 0; i < 10; i++ {
		p.n = i
		if c.n == limit {
			return c.n
		}
	}
	return -1
}

// mustPositive panics while a handle is alive; the caller recovers.
func mustPositive(k int) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprint("recovered: ", r)
		}
	}()
	c := counter{res: &Res{name: "m"}}
	bump(&c, k)
	if c.n <= 0 {
		panic("not positive")
	}
	return fmt.Sprint("ok ", c.n)
}

func main() {
	live := counter{res: &Res{name: "live"}}
	lp := &live
	lp.n = 1
	fmt.Println(live.n, drops.Load()) // 1 0: nothing dropped yet

	t := New()
	t2 := t.Clone()
	fmt.Println(t.cow.gen, t2.cow.gen) // 0 0
	t.cow.gen = 1
	t2.cow.gen = 2
	t3 := t.Clone()
	t3.cow.gen++
	fmt.Println(t.cow.gen, t2.cow.gen, t3.cow.gen) // 1 2 2

	fmt.Println(written())
	fmt.Println(zeroThenAddr())
	fmt.Println(perIteration())
	fmt.Println(findFirst(4), findFirst(20))
	fmt.Println(mustPositive(3))
	fmt.Println(mustPositive(-1))
}
