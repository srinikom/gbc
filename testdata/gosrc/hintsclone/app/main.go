// A program whose dependency needs //gbc:clone on a field, given by
// gbc.hints (M97 T2, TestHintsCloneField).
package main

import (
	"fmt"

	"example.com/text"
)

func main() {
	for _, n := range text.Words([]byte("go to gbc")) {
		fmt.Println(string(n.Literal))
	}
}
