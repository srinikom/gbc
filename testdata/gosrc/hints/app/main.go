// A program whose dependency needs a directive, given by gbc.hints
// (M50 T6, TestHintsApplied).
package main

import (
	"fmt"

	"example.com/counter"
)

func main() {
	a, b := counter.Pair()
	a.Inc()
	b.Inc()
	fmt.Println(a.N, b.N)
}
