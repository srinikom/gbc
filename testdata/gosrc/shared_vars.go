// //gbc:shared on a variable (M53 T2, proposal P5;
// docs/design/0040-go-source-mode.md "//gbc:shared on a variable"):
// Go maps and slices assigned to several variables share their
// elements. GBC values have one owner, so the directive makes the value
// a counted handle, rc[cell[...]], that each statement borrows at run
// time. TestSharedVars runs this against go run.
package main

import "fmt"

func bump(m map[string]int, k string) { m[k]++ }

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func main() {
	//gbc:shared
	hits := map[string]int{}
	a, b := hits, hits
	a["x"]++
	b["x"]++
	b["y"] = 5
	fmt.Println(hits["x"], hits["y"], len(hits))
	bump(a, "z")
	fmt.Println("total", total(b))
	delete(a, "y")
	for k, v := range hits {
		if k == "x" {
			fmt.Println("left", k, v)
		}
	}
	fmt.Println(len(b))

	//gbc:shared
	var xs = []int{1, 2, 3}
	ys := xs
	ys[0] = 9
	fmt.Println(xs[0], xs[1:], len(ys))
}
