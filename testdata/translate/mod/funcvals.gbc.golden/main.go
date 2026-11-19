package main

import (
	"fmt"
	"strings"

	"example.com/funcvals/text"
)

func main() {
	words := []string{"Go", "Gbc"}
	fmt.Println(strings.Join(text.Apply(words[:], text.Shout)[:], &" "))
	f := text.Whisper
	fmt.Println(f("QUIET"))
	fmt.Println(text.Twice(&"ab"))
	g := text.Shout
	if len(words) > 1 {
		g = text.Whisper
	}
	fmt.Println(g("Y"), strings.Join(text.Apply(words[:], g)[:], &","))
}
