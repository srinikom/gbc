package main

// Cleanup while unwinding (docs/design/0009-panics.md): every owned value
// live at a panic is destroyed exactly once — loop variables and
// accumulators, values already moved into a statement whose check fails,
// map entries and the value of a failed insert, closure environments,
// interface boxes, every frame of a recursion. The fixture runs with the
// leak checker.

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("  drop", r.name) }

func mk(name string) Res { return Res{name: name} }

type Pair struct {
	label string
	n     int
}

type Shape interface{ Area() int }

type Sq struct {
	r Res
	s int
}

func (q *Sq) Area() int {
	if q.s < 0 {
		panic("negative side")
	}
	return q.s * q.s
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "->", r)
		}
	}()
	f()
}

func loopPanic(n int) {
	acc := []Res{}
	for i := 0; i < n; i++ {
		r := mk(fmt.Sprint("loop", i))
		if i == 2 {
			var xs []int
			_ = xs[i]
		}
		acc = append(acc, r)
	}
}

func moveThenCheck(xs []int, i int) Pair {
	s := fmt.Sprint("label-", i)
	return Pair{label: s, n: xs[i]} // s moved into the aggregate, then the index fails
}

func mapPanic() {
	m := map[string]Res{}
	m["a"] = mk("map-a")
	m["b"] = mk("map-b")
	var nilm map[string]Res
	nilm["c"] = mk("map-c") // the value is destroyed when the insert panics
}

// closure returns an owning closure: r moves into its environment.
//
//gbc:param r=own
func closure(r Res) func() int {
	return func() int {
		fmt.Println("  closure sees", r.name)
		var p *int
		return *p
	}
}

func closurePanic() {
	f := closure(mk("captured"))
	f()
}

func ifacePanic() {
	var s Shape = &Sq{r: mk("square"), s: -1}
	fmt.Println(s.Area())
}

func deep(n int) int {
	r := mk(fmt.Sprint("deep", n))
	_ = r
	if n == 0 {
		return 10 / n
	}
	return deep(n-1) + 1
}

func assertPanic() {
	b := &Res{name: "boxed"}
	var a any = b
	s := a.(*string)
	fmt.Println(*s)
}

// Borrowing values with Drop are destroyed while unwinding, while the
// data they borrow is still valid.
//
//gbc:borrows
type Span struct {
	log *[]string
	tag string
}

//gbc:drop
func (s *Span) Drop() { *s.log = append(*s.log, "end "+s.tag) }

func newSpan(log *[]string, tag string) Span { return Span{log: log, tag: tag} }

//gbc:param log=mut
func spans(log *[]string, fail bool) {
	outer := newSpan(log, "outer")
	_ = outer.tag
	if fail {
		var p *int
		fmt.Println(*p)
	}
}

func main() {
	var log []string
	try("span", func() { spans(&log, true) })
	spans(&log, false)
	fmt.Println(log)
	try("loop", func() { loopPanic(5) })
	try("aggregate", func() {
		xs := []int{1, 2}
		p := moveThenCheck(xs, 7)
		fmt.Println(p.label)
	})
	try("map", mapPanic)
	try("closure", closurePanic)
	try("iface", ifacePanic)
	try("deep", func() { fmt.Println(deep(3)) })
	try("assert", assertPanic)
	fmt.Println("done")
}
