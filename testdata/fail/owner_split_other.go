package main

// A variable that is a new slice on one path and a re-slice of another
// variable on the other (x/text's resizeRange) is not split (docs/design/
// 0072-translator-corpus-gaps-4.md decision 8): it would need a
// maybe-owned local.

import "fmt"

type buffer struct{ b []byte }

func (s *buffer) resizeRange(n int) {
	var b []byte
	if n <= cap(s.b) {
		b = s.b[:n]
	} else {
		b = make([]byte, n) // ERROR translate "b is assigned a borrow (s.b[:n], line 15) and an owned value here"
		copy(b, s.b)
	}
	s.b = b
}

func main() {
	s := &buffer{b: []byte("hi")}
	s.resizeRange(5)
	fmt.Println(len(s.b))
}
