package main

import (
	"fmt"

	"example.com/funcvalue/text"
)

func apply(f func(string) string, s string) string { return f(s) }

func main() {
	fmt.Println(apply(text.Shout, "hi")) // CANNOT "text.Shout is used as a function value, but package text borrows its parameter s (ref); add //gbc:param s=own above text.go:8 so it takes Go's owned parameters"
	fmt.Println(text.Loud("a"))
}
