package main

// After the split (docs/design/0072-translator-corpus-gaps-4.md decision
// 8) the owner is hidden: growing the variable, which needs the owner,
// is rejected.

import "fmt"

func trimPrefix(a, b []rune) ([]rune, []rune) {
	var i int
	for m := min(len(a), len(b)); i < m && a[i] == b[i]; i++ {
	}
	return a[i:], b[i:]
}

func grow(a, b string) int {
	s1 := []rune(a)
	s2 := []rune(b)
	s1, s2 = trimPrefix(s1, s2)
	s1 = append(s1, 'x') // ERROR type "cannot append to a view: s1 borrows a fixed window of a slice"
	return len(s1) + len(s2)
}

func main() { fmt.Println(grow("ab", "ac")) }
