package main

// A variable split into a hidden owner and a view (docs/design/0072-
// translator-corpus-gaps-4.md decision 8) is a view from the split on:
// returning it as an owned slice is rejected.

import "fmt"

func trimPrefix(a, b []rune) ([]rune, []rune) {
	var i int
	for m := min(len(a), len(b)); i < m && a[i] == b[i]; i++ {
	}
	return a[i:], b[i:]
}

func rest(a, b string) []rune {
	s1 := []rune(a)
	s2 := []rune(b)
	s1, s2 = trimPrefix(s1, s2)
	fmt.Println(len(s2))
	return s1 // ERROR type "cannot use s1 (type view[int32]) as type []int32 in return statement"
}

func main() { fmt.Println(string(rest("abc", "abd"))) }
