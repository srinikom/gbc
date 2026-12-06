// gocompat
package main

// m[k](x) on a map of closures borrows the entry mutably for the call:
// calling a closure may update what it captured
// (docs/design/0066-translator-corpus-gaps-3.md decision 7).

import "fmt"

func counters() map[string]func(int) int {
	a, b := 0, 100
	return map[string]func(int) int{
		"a": func(d int) int { a += d; return a },
		"b": func(d int) int { b -= d; return b },
	}
}

func main() {
	n := 0
	m := map[string]func() int{}
	m["a"] = func() int { n++; return n }
	fmt.Println(m["a"](), m["a"]())

	c := counters()
	for _, k := range []string{"a", "b", "a"} {
		fmt.Println(k, c[k](5))
	}
	if f, ok := c["missing"]; !ok {
		fmt.Println("missing", f == nil)
	}
}
