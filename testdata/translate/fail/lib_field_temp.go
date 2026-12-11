package main

// A struct with a bufio.Reader field borrows its reader (docs/design/
// 0073-borrowing-struct-shapes.md decision 4, M97 T6); one returned
// beyond the reader it was built over is the checker's lifetime error
// at the Go line (google/shlex's shape with the reader made inside).

import (
	"bufio"
	"fmt"
	"strings"
)

type Tokenizer struct {
	input bufio.Reader
}

func NewTokenizer(s string) *Tokenizer {
	return &Tokenizer{input: *bufio.NewReader(strings.NewReader(s))} // CANNOT "cannot return a reference to local variable"
}

func (t *Tokenizer) Next() (byte, error) { return t.input.ReadByte() }

func main() {
	t := NewTokenizer("ab")
	b, _ := t.Next()
	fmt.Println(b)
}
