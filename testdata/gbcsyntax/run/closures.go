//go:build gbc

package main

// Closures and function values (docs/design/0004-closures.md). Built with
// the leak check: owning closures must free their environments.

import "fmt"

type Res struct{ Name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.Name) }

type Counter struct{ N int }

func (c mut[Counter]) Inc() { c.N++ }

type Button struct {
	Label   string
	OnClick *func(string) string
}

func apply(v mutview[int], f func(int) int) {
	for i := range v {
		v[i] = f(v[i])
	}
}

func each(v view[string], f func(int, ref[string])) {
	for i := range v {
		f(i, &v[i])
	}
}

func twice(f func(int) int, x int) int { return f(f(x)) }

func double(x int) int { return x * 2 }

func counter(start int) *func() int {
	n := start
	return &func() int {
		n++
		return n
	}
}

// insertion sort with a comparison callback
func sortBy(v mutview[int], less func(int, int) bool) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && less(v[j], v[j-1]); j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func compose(f *func(int) int, g *func(int) int) *func(int) int {
	return &func(x int) int { return g(f(x)) }
}

func withResource(name string, body func(ref[Res])) {
	r := Res{Name: name}
	body(&r)
}

func early(flag bool) string {
	log := ""
	defer func() { fmt.Println("deferred sees:", log) }()
	log = "start"
	if flag {
		log = "early"
		return clone(log) // returning log itself would move it before the deferred call
	}
	log = "late"
	return clone(log)
}

func deferArgs() {
	n := 1
	defer func(at int) { fmt.Println("deferred at", at, "now", n) }(n)
	n = 42
}

func main() {
	// borrowing closures see and update the captured variables
	k := 3
	s := []int{5, 1, 4, 2}
	apply(mut(s[:]), func(x int) int { return x * k })
	fmt.Println(s)
	total := 0
	add := func(x int) { total += x }
	add(1)
	add(2)
	fmt.Println(total)
	sortBy(mut(s[:]), func(a, b int) bool { return a < b })
	fmt.Println(s)
	desc := func(a, b int) bool { return a > b }
	sortBy(mut(s[:]), desc)
	sortBy(mut(s[1:]), desc) // desc reborrowed implicitly: still usable
	fmt.Println(s)

	// captured strings and structs, mut methods on captures
	names := []string{"ann", "bob"}
	out := ""
	each(names[:], func(i int, n ref[string]) { out += fmt.Sprintf("%d=%s ", i, *n) })
	fmt.Println(out)
	c := Counter{}
	bump := func() { c.Inc() }
	bump()
	bump()
	fmt.Println(c.N)

	// named functions as values
	fmt.Println(twice(double, 5), twice(func(x int) int { return x + k }, 1))
	var g *func(int) int = double
	fmt.Println(g(21))

	// owning closures: generators, composition, struct fields, slices
	next := counter(10)
	next()
	fmt.Println(next(), next())
	inc := &func(x int) int { return x + 1 }
	h := compose(inc, g) // inc and g move into h
	fmt.Println(h(4))
	greeting := "hi "
	b := Button{Label: "ok", OnClick: &func(who string) string { return greeting + who }}
	fmt.Println(b.OnClick("eve"), b.Label)
	fns := []*func() int{counter(0), counter(100)}
	fns = append(fns, &func() int { return -1 })
	for i := range fns {
		fmt.Print(fns[i](), " ")
	}
	fmt.Println()
	fmt.Println(twice(h, 0)) // *func borrowed as func

	// nil owning closures; reassignment destroys the old environment
	var none *func()
	fmt.Println(none == nil, h != nil)
	r1 := Res{Name: "env1"}
	holder := &func() { fmt.Println("using", r1.Name) }
	holder()
	holder = &func() { fmt.Println("replaced") } // drops env1 now
	holder()

	// borrowing closures over Drop types never destroy them
	withResource("file", func(r ref[Res]) { fmt.Println("in body", r.Name) })

	// nested closures and immediately invoked literals
	nest := func(x int) int {
		inner := func() int { return x + k }
		return inner() * 2
	}
	fmt.Println(nest(1))
	func() { total++ }()
	fmt.Println(total)

	// defer
	fmt.Println(early(true), early(false))
	deferArgs()
	fmt.Println("end")
}
