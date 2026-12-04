// //gbc:borrows (M48 T14, docs/design/0040-go-source-mode.md decision
// 4): a tokenizer holding a sub-slice of its input. Tokenizer becomes
// Tokenizer[a lifetime] with src view[byte, a] (0025 infers that much),
// and the directive admits its constructor, which 0025 rejects:
// NewTokenizer becomes func NewTokenizer[a lifetime](src view[byte, a])
// Tokenizer[a], returning the struct by value. Next's tokens borrow the
// input, not the tokenizer. TestBorrowsStruct runs it against go run
// and checks the signatures.
package main

import "fmt"

//gbc:borrows
type Tokenizer struct {
	src []byte
	pos int
}

func NewTokenizer(src []byte) *Tokenizer {
	return &Tokenizer{src: src}
}

func (t *Tokenizer) Next() ([]byte, bool) {
	for t.pos < len(t.src) && t.src[t.pos] == ' ' {
		t.pos++
	}
	if t.pos >= len(t.src) {
		return t.src[t.pos:], false
	}
	start := t.pos
	for t.pos < len(t.src) && t.src[t.pos] != ' ' {
		t.pos++
	}
	return t.src[start:t.pos], true
}

func main() {
	input := []byte("let x = 42 ;")
	tk := Tokenizer{src: input[4:]}
	n := 0
	for {
		tok, ok := tk.Next()
		if !ok {
			break
		}
		n++
		fmt.Printf("%q\n", tok)
	}
	t2 := NewTokenizer(input)
	a, _ := t2.Next()
	fmt.Println(n, string(a))
}
