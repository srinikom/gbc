package main

// A conversion between pointers to defined struct types needs identical
// underlying types (docs/design/0072-translator-corpus-gaps-4.md
// decision 7h, as Go).

import "fmt"

type Tokenizer struct{ input string }

type Lexer struct {
	input string
	pos   int
}

func main() {
	t := &Tokenizer{input: "a b"}
	l := (*Lexer)(t) // ERROR type "cannot convert t"
	fmt.Println(l.pos)
}
