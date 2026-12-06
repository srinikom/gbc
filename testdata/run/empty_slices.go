// gocompat
package main

// Empty non-nil slices (docs/design/0054-empty-slices.md): make, empty
// literals and conversions of "" give an empty slice that is not nil;
// the zero value, nil, variadics without arguments and appending nothing
// to a nil slice stay nil. The rows of 0054's inventory that Go can
// observe on owned slices (GBC views, which read-only slice parameters
// and sub-slices become, are not compared with nil). Every slice below
// is made fresh where it is used: GBC slices have one owner.

import "fmt"

type holder struct {
	S []int
	N int
}

func empty() []int { return []int{} }

func none() []int { return nil }

// variadic keeps its argument (an owned slice), so it can be compared
func variadic(xs ...int) []int { return xs }

// show returns s, so it takes an owned slice (not a view)
func show(name string, s []int) []int {
	fmt.Printf("%s: nil=%v len=%d cap=%d %v %#v\n", name, s == nil, len(s), cap(s), s, s)
	return s
}

func index(s []int, i int) (v int, err any) {
	defer func() { err = recover() }()
	return s[i], nil
}

func main() {
	var zero []int
	zero = show("zero", zero)
	show("literal", []int{})
	show("make", make([]int, 0))
	show("make 0 0", make([]int, 0, 0))
	show("make 0 5", make([]int, 0, 5))
	show("nil", nil)
	n := 0
	show("make n", make([]int, n))

	// conversions of the empty string
	b := []byte("")
	r := []rune("")
	fmt.Println("bytes", b == nil, len(b), "runes", r == nil, len(r))
	fmt.Printf("%q %q %q\n", string(b), string(r), string([]byte{}))

	// zero values in structs, composite literals of structs
	var h holder
	h2 := holder{S: []int{}}
	fmt.Println("struct", h.S == nil, h2.S == nil)
	fmt.Printf("%#v %#v %v %v\n", h, h2, h, h2)

	// variadic without arguments is nil
	fmt.Println("variadic", variadic() == nil, variadic(1) == nil)

	// append: nothing keeps nil/empty, elements grow from either
	var nothing []int // append of no values (go vet rejects a literal append(s))
	a1 := append(none(), nothing...)
	a2 := append(empty(), nothing...)
	fmt.Println("append nothing", a1 == nil, a2 == nil)
	a3 := append(none(), none()...)
	a4 := append(empty(), empty()...)
	a5 := append(none(), empty()...)
	fmt.Println("append empty spread", a3 == nil, a4 == nil, a5 == nil)
	g := []int{}
	g = append(g, 1)
	g = append(g, 2, 3)
	fmt.Println("grown", g, len(g), cap(g) >= 3)
	z := none()
	z = append(z, 4)
	fmt.Println("grown nil", z, z == nil)
	e2 := []int{}
	e2 = append(e2, e2...)
	fmt.Println("self empty", e2 == nil, len(e2))
	e2 = append(e2, 7)
	e2 = append(e2, e2...)
	fmt.Println("self", e2)

	// slicing: appending a sub-slice of nothing
	s1 := append(none(), zero[0:0]...)
	e := empty()
	s2 := append(empty(), e[0:0]...)
	full := []int{1, 2, 3}
	fmt.Println("slice", s1 == nil, s2 == nil, len(full[3:]), len(e[:0]))
	fmt.Printf("%v %v %v\n", zero[:], e[:], full[3:])

	// copy and clear
	fmt.Println("copy", copy(e, full), copy(full, e), copy(zero, e), full)
	clear(e)
	clear(zero)
	fmt.Println("clear", e == nil, zero == nil)

	// clones (//gbc:clone) keep nil and empty apart
	cn := none()
	//gbc:clone
	cn2 := cn
	ce := empty()
	//gbc:clone
	ce2 := ce
	fmt.Println("clones", cn == nil, cn2 == nil, ce == nil, ce2 == nil)
	src := []int{5, 6}
	//gbc:clone
	sub := src[1:1]
	fmt.Println("sub-slice clone", sub == nil, len(sub))
	sub = append(sub, 9)
	var nz []int
	//gbc:clone
	sub2 := nz[0:0]
	fmt.Println("nil sub-slice clone", sub2 == nil)
	sub2 = append(sub2, 1)
	fmt.Println(sub, sub2)

	// indexing an empty slice panics
	_, err := index(empty(), 0)
	fmt.Println("index:", err)

	// any, channels, maps
	var x any = []int{}
	var y any = none()
	fmt.Printf("%v %#v %v %#v\n", x, x, y, y)
	ch := make(chan []int, 2)
	ch <- []int{}
	ch <- nil
	c1 := <-ch
	c2 := <-ch
	fmt.Println("chan", c1 == nil, c2 == nil)
	m := map[string][]int{"e": {}, "n": nil}
	fmt.Println("map", m["e"] == nil, m["n"] == nil, m["missing"] == nil)

	// strings
	ss := []string{}
	ss = append(ss, "a")
	fmt.Println(ss, len(ss))
	es := make([]string, 0)
	fmt.Printf("%#v %v\n", es, es == nil)

	// nested
	nested := [][]int{{}, nil, {1}}
	for i := range nested {
		fmt.Println("nested", i, nested[i] == nil, len(nested[i]))
	}
	fmt.Printf("%#v\n", nested)

	// maps: make and literals are already non-nil
	var nm map[string]int
	em := map[string]int{}
	mm := make(map[string]int)
	fmt.Println("maps", nm == nil, em == nil, mm == nil)
	fmt.Printf("%#v %#v %#v\n", nm, em, mm)
	clear(em)
	fmt.Println("cleared map", em == nil)
}
