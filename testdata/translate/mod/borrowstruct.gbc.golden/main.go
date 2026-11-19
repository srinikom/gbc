package main

import (
	"fmt"

	"example.com/borrowstruct/lex"
)

func main() {
	buf := []byte("the quick  brown fox")
	l := lex.Lexer{Src: buf[:]}
	var words []string
	for {
		w := l.Word()
		if len(w) == 0 {
			break
		}
		words = append(words, string(w))
	}
	fmt.Println(len(words), words)
	l2 := lex.Lexer{Src: buf[:]}
	first := l2.Word()
	fmt.Println(string(first), string(l2.Rest()))
}
