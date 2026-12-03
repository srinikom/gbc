// The same error with and without -explain (M47 T14): line 13 uses a
// slice after Go shared it with b (line 11). Plain: one Go-only error.
// With -explain: notes with the GBC form of line 13 and the inferred
// signature of twoNames.
package main

import "fmt"

func twoNames(s string) []int {
	a := []int{len(s), 2, 3}
	b := a
	b[0] = 9
	return a
}

func main() { fmt.Println(twoNames("go")) }
