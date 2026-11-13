// gocompat

// Maps: Go-compatible subset (docs/design/0007-maps.md). Output must match
// `go run` exactly: printing sorts keys, so iteration order never shows.

package main

import "fmt"

type Point struct{ X, Y int }

type Grid struct {
	Cells map[Point]byte
	Name  string
}

func count(s string) map[string]int {
	m := make(map[string]int, len(s))
	for i := 0; i < len(s); i++ {
		m[s[i:i+1]]++
	}
	return m
}

func main() {
	c := count("abacba")
	fmt.Println(c, len(c))
	fmt.Println(c["a"], c["zz"])
	if n, ok := c["b"]; ok {
		fmt.Println("b", n)
	}
	if _, ok := c["q"]; !ok {
		fmt.Println("no q")
	}
	g := Grid{Cells: map[Point]byte{}, Name: "g"}
	g.Cells[Point{1, 1}] = '#'
	g.Cells[Point{0, 2}] = '.'
	g.Cells[Point{0, -1}] = '@'
	fmt.Println(g.Cells, len(g.Cells), g)
	inf, zero := 1.0, 0.0
	for i := 0; i < 2000; i++ {
		inf *= 2
	}
	fs := map[float64]string{2.5: "x", -1: "y", inf: "inf"}
	fs[zero] = "zero"
	fs[-zero] = "negzero"
	nan := zero / zero
	fs[nan] = "n1"
	fs[nan] = "n2"
	fmt.Println(len(fs), fs[nan] == "")
	bs := map[bool]int{true: 1, false: 0}
	fmt.Println(bs)
	nested := map[string]map[string]int{"x": {"a": 1}}
	nested["y"] = map[string]int{"b": 2, "c": 3}
	nested["x"]["z"] = 26
	fmt.Println(nested, len(nested["y"]))
	ints := map[int]int{}
	for i := 0; i < 100; i++ {
		ints[i%7] += i
	}
	fmt.Println(ints)
	arr := map[[2]int][]string{}
	arr[[2]int{1, 2}] = append(arr[[2]int{1, 2}], "p")
	arr[[2]int{1, 2}] = append(arr[[2]int{1, 2}], "q")
	arr[[2]int{0, 9}] = nil
	fmt.Println(arr)
	var nilm map[string]bool
	fmt.Println(nilm, len(nilm), nilm["x"], nilm == nil)
	delete(nilm, "x")
	total := 0
	for k, v := range ints {
		total += k * v
	}
	fmt.Println(total)
	for i := 0; i < 50; i++ {
		ints[i] = i
		delete(ints, i-3)
	}
	fmt.Println(len(ints), ints)
	type8 := map[int8]uint{-3: 1, 4: 2, -128: 3}
	fmt.Println(type8)
}
