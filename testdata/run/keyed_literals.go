// gocompat
package main

// Keyed array and slice literals (docs/design/0033-go-language-gaps.md
// decision 2): Go's index rules, [...] and slice lengths from the highest
// index, zero-filled gaps, elements evaluated in source order.

import "fmt"

const two = 2

func name(i int) string {
	fmt.Println("eval", i)
	return fmt.Sprint("n", i)
}

func main() {
	b := [...]int{100, 3: 400, 500}
	fmt.Println(len(b), b)
	names := []string{2: "c"}
	fmt.Println(len(names), names, names[0] == "")
	c := [5]string{4: "e", 1: "b", "c"}
	fmt.Printf("%q\n", c)
	order := []string{3: name(3), 0: name(0), name(1)}
	fmt.Printf("%q %d\n", order, len(order))
	m := [...][]int{two: {1, 2}, 0: nil}
	fmt.Println(len(m), m)
	var r = [...]rune{'a': 1, 'c': 3}
	fmt.Println(len(r), r[97], r[99])
}
