// //gbc:clone on statements (M48 T6, docs/design/0040-go-source-mode.md
// decision 4): each marked statement copies where Go shares, so the
// program compiles, and its output differs from Go's where a copy is
// written afterwards. That is the class 2 difference the directive
// acknowledges. TestCloneSites checks both outputs:
//
// go run prints:
//
//	[9 2 3] [9 2 3]
//	[7 2] [7 2]
//	[x] [x y]
//	[{[0 2]} {[0 4]}] [{[0 2]} {[0 4]}]
//	[2 3 42] [1 2 3 42]
//
// gbc prints (clone_sites.out):
//
//	[1 2 3] [9 2 3]
//	[1 2] [7 2]
//	[x] [x y]
//	[{[1 2]} {[3 4]}] [{[0 2]} {[0 4]}]
//	[2 3 42] [1 2 3 4]
package main

import "fmt"

type Box struct{ items []int }

type Row struct{ cells []int }

func store(b *Box, xs []int) { b.items = xs }

func main() {
	// 0040's rejected example, accepted with the directive
	a := []int{1, 2, 3}
	//gbc:clone
	b := a
	b[0] = 9
	fmt.Println(a, b)

	// a call that keeps its argument
	xs := []int{1, 2}
	box := &Box{}
	//gbc:clone
	store(box, xs)
	box.items[0] = 7
	fmt.Println(xs, box.items)

	// appending to a copy: Go's append also copies here (capacity 1),
	// so both builds print the same
	s := []string{"x"}
	//gbc:clone
	t := s
	t = append(t, "y")
	fmt.Println(s, t)

	// a range loop's element copies (the directive covers the header)
	rows := []Row{{[]int{1, 2}}, {[]int{3, 4}}}
	var out []Row
	//gbc:clone
	for _, r := range rows {
		out = append(out, r)
	}
	for i := range out {
		out[i].cells[0] = 0
	}
	fmt.Println(rows, out)

	// appending to a sub-slice (M53 T6): Go writes the append into the
	// shared array; the copy keeps it
	ws := []int{1, 2, 3, 4}
	//gbc:clone
	part := ws[1:3]
	part = append(part, 42)
	fmt.Println(part, ws)
}
