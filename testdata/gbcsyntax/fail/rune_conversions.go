//go:build gbc

package main

// Rune conversions (docs/design/0043-translator-corpus-gaps.md decision
// 6): only a string converts to []rune and only a []rune (or a view of
// runes, or a borrow of either) to a string; other element types stay
// rejected, as in Go.

import "fmt"

func main() {
	n := 5
	r := []rune(n)                  // ERROR type "cannot convert n (type int) to type []int32"
	w := string([]int64{1, 2})      // ERROR type "cannot convert []int64{...} (type []int64) to type string"
	b := []rune([]byte("x"))        // ERROR type "to type []int32"
	u := []uint16("x")              // ERROR type "(type string) to type []uint16"
	s := "ok"
	rs := &s
	fmt.Println(string([]rune(*rs)), len([]rune(rs)), r, w, b, u)
}
