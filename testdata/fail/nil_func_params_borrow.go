package main

// A function parameter stored in a field is an owning closure (docs/
// design/0072-translator-corpus-gaps-4.md decision 7d): a literal
// passed for it cannot capture a borrowed value.

import "fmt"

type Matcher struct {
	IsJunk func(string) bool
}

func New(isJunk func(string) bool) *Matcher {
	return &Matcher{IsJunk: isJunk}
}

func count(words []string, limit *int) int {
	m := New(func(s string) bool { return len(s) > *limit }) // ERROR lifetime "owning closure cannot capture limit"
	n := 0
	for _, w := range words {
		if m.IsJunk(w) {
			n++
		}
	}
	return n
}

func main() {
	l := 2
	fmt.Println(count([]string{"a", "abc"}, &l))
}
