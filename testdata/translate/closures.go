package main

import (
	"fmt"
	"sort"
	"strings"
)

func counter() func() int {
	n := 0
	return func() int {
		n++
		return n
	}
}

func apply(xs []int, f func(int) int) []int {
	out := make([]int, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func filter(words []string, keep func(string) bool) []string {
	var out []string
	for _, w := range words {
		if keep(w) {
			out = append(out, w)
		}
	}
	return out
}

type Handler struct {
	name string
	fn   func(int) int
}

func main() {
	next := counter()
	next()
	next()
	fmt.Println(next())
	k := 3
	fmt.Println(apply([]int{1, 2, 3}, func(x int) int { return x * k }))
	total := 0
	for _, v := range apply([]int{4, 5}, func(x int) int { total += x; return -x }) {
		fmt.Print(v, " ")
	}
	fmt.Println(total)
	words := strings.Fields("apple Banana cherry date Elder fig")
	long := filter(words, func(s string) bool { return len(s) > 4 })
	upper := filter(words, func(s string) bool { return strings.ToUpper(s[:1]) == s[:1] })
	sort.Strings(long)
	fmt.Println(long, upper)
	hs := []Handler{
		{"double", func(x int) int { return 2 * x }},
		{"square", func(x int) int { return x * x }},
	}
	for _, h := range hs {
		fmt.Println(h.name, h.fn(7))
	}
	defer fmt.Println("deferred", total)
	func() {
		total = 100
	}()
	fmt.Println("end", total)
}
