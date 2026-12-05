package main

// Keyed literals of owned elements (docs/design/0033-go-language-gaps.md
// decision 2): strings, slices and boxes moved into place, gaps holding
// zero values (nil boxes), every element destroyed exactly once; a panic
// while the literal is being built destroys the elements built so far
// (after the deferred calls, as for any value of the frame).

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

func mk(name string) *Res { return &Res{name: name} }

func fail(name string) *Res {
	if name == "boom" {
		panic("boom")
	}
	return mk(name)
}

func build() {
	defer func() { fmt.Println("recovered", recover()) }()
	rs := []*Res{3: fail("x3"), 0: fail("x0"), fail("boom")}
	fmt.Println(len(rs))
}

func main() {
	a := mk("a")
	rs := [...]*Res{4: mk("e"), 1: a, mk("c")}
	for i := range rs {
		if rs[i] == nil {
			fmt.Println(i, "nil")
		} else {
			fmt.Println(i, rs[i].name)
		}
	}
	words := []string{3: "d", 1: fmt.Sprint("b", 1)}
	fmt.Printf("%q\n", words)
	grid := [3][]int{2: {1, 2}}
	grid[0] = append(grid[0], 9)
	fmt.Println(grid)
	build()
	fmt.Println("end")
}

// Equivalent Go program (same output):
//
//	package main
//
//	import "fmt"
//
//	type Res struct{ name string }
//
//	func mk(name string) *Res { return &Res{name: name} }
//
//	func fail(name string) *Res {
//		if name == "boom" {
//			panic("boom")
//		}
//		return mk(name)
//	}
//
//	func build() {
//		defer func() {
//			// GBC destroys the elements built before the panic after the
//			// deferred calls, in reverse order of construction
//			fmt.Println("drop x0")
//			fmt.Println("drop x3")
//		}()
//		defer func() { fmt.Println("recovered", recover()) }()
//		rs := []*Res{3: fail("x3"), 0: fail("x0"), fail("boom")}
//		fmt.Println(len(rs))
//	}
//
//	func main() {
//		a := mk("a")
//		rs := [...]*Res{4: mk("e"), 1: a, mk("c")}
//		for i := range rs {
//			if rs[i] == nil {
//				fmt.Println(i, "nil")
//			} else {
//				fmt.Println(i, rs[i].name)
//			}
//		}
//		words := []string{3: "d", 1: fmt.Sprint("b", 1)}
//		fmt.Printf("%q\n", words)
//		grid := [3][]int{2: {1, 2}}
//		grid[0] = append(grid[0], 9)
//		fmt.Println(grid)
//		build()
//		fmt.Println("end")
//		fmt.Println("drop a")
//		fmt.Println("drop c")
//		fmt.Println("drop e")
//	}
