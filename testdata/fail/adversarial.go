package main

// Soundness regression cases: each would cause a use-after-free or aliasing
// violation if accepted.

import "sync"

type N struct {
	V    int
	Next *N
}

type S struct{ A []int }

func (s mut[S]) Reset() { s.A = nil }

func (s ref[S]) First() ref[int] { return &s.A[0] }

func get(s ref[[]string]) ref[string] { return &(*s)[0] }

func pick(a ref[int], b mut[[]int]) ref[int] { return a }

func elem(m mut[[]int]) ref[int] { return &(*m)[0] }

func id(r ref[[]int]) ref[[]int] { return r }

func boxFieldThenFree() {
	b := &N{V: 1}
	r := &b.V
	b = nil // ERROR borrow "cannot assign to b because it is borrowed"
	println(*r)
}

func returnedElemThenClear() {
	xs := []string{"a"}
	r := get(&xs)
	xs = nil // ERROR borrow "cannot assign to xs because it is borrowed"
	println(*r)
}

func methodRefThenMutate() {
	s := S{A: []int{1}}
	f := s.First()
	s.Reset() // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	println(*f)
}

func conservativeResult() {
	x := 1
	v := []int{1}
	r := pick(&x, mut(v))
	v = append(v, 2) // ERROR borrow "cannot assign to v because it is borrowed"
	println(*r)
}

func loopScoped() {
	var r ref[int]
	for i := 0; i < 3; i++ {
		x := i
		r = &x // ERROR lifetime "x does not live long enough"
	}
	println(*r) // ERROR init "use of possibly uninitialized r"
}

func reborrowThenGrow() {
	v := []int{1}
	m := mut(v)
	r := elem(m)
	*m = append(*m, 5) // ERROR borrow "cannot assign to *m because it is borrowed"
	println(*r)
}

func boxAliasAfterMove() {
	b := &N{V: 1}
	c := b
	b.V = 2 // ERROR move "cannot assign to b.V: b was moved"
	println(c.V)
}

func mutThroughShared() {
	s := []int{1, 2}
	p := &s
	q := mut(*p) // ERROR mutability "cannot borrow *p as mutable, as it is behind a shared reference"
	println(len(*q))
}

func takeWhileBorrowed() {
	s := "a"
	r := &s
	t := take(s) // ERROR borrow "cannot take s because it is borrowed"
	println(*r, t)
}

func consume(s S) {}

func moveWhileFieldBorrowed() {
	t := S{A: []int{1}}
	r := &t.A
	consume(t) // ERROR borrow "cannot move out of t because it is borrowed"
	println(len(*r))
}

func mutRefMovedThenUsed() {
	x := 1
	m := mut(x)
	m2 := m
	*m = 2 // ERROR move "use of moved value: m"
	println(*m2)
}

func appendWhileElemBorrowed() {
	xs := []int{1, 2, 3}
	for i := range xs {
		r := &xs[i]
		xs = append(xs, *r) // ERROR borrow "cannot assign to xs because it is borrowed"
		println(*r)
	}
}

func outlivesThroughIdentity() {
	var out ref[[]int]
	{
		v := []int{1}
		out = id(&v) // ERROR lifetime "v does not live long enough"
	}
	println(len(*out))
}

func nestedBoxFreed() {
	n := &N{Next: &N{V: 2}}
	r := &n.Next.V
	n.Next = nil // ERROR borrow "cannot assign to n.Next because it is borrowed"
	println(*r)
}

func conditionalBorrowThenMove() {
	s := "abc"
	var r ref[string]
	if len(s) > 1 {
		r = &s
	}
	t := s // ERROR borrow "cannot move out of s because it is borrowed"
	if len(t) > 0 {
		println(*r) // ERROR init "use of possibly uninitialized r"
	}
}

func swapSame(a mut[int], b mut[int]) {}

func aliasedMutArgs() {
	x := 1
	swapSame(mut(x), mut(x)) // ERROR borrow "cannot borrow x as mutable more than once at a time"
}

// a closure that shares a cell, moved into a goroutine, while the
// spawning function borrows the cell: unsynchronized borrow flags (0032
// T4; accepted before M37)
func closureCellToGoroutine() {
	c := cell(0)
	f := func() int {
		g := c.Borrow()
		v := *g
		g.Release()
		return v
	}
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) }) // ERROR send "the goroutine cannot call f, which captures c (type cell[int])"
	g := c.BorrowMut()
	*g = 5
	g.Release()
	wg.Wait()
}

// an opaque func value moved into a goroutine while the cell it shares
// is borrowed by the spawning thread: unsynchronized borrow flags
// (accepted before the wg.Go func-value fix)
func funcParamCellToGoroutine(f func() int, c ref[cell[int]]) {
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) }) // ERROR send "the goroutine cannot call f (type func() int): its captures are not known here"
	g := c.BorrowMut()
	*g = 1
	g.Release()
	wg.Wait()
}

func main() {}
