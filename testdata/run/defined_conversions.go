// gocompat

// Defined types and assertions (docs/design/0072-translator-corpus-
// gaps-4.md decision 7g-j): tlog's NodeHash returning sha256.Sum256 as
// Hash; shlex's NewLexer converting *Tokenizer to *Lexer and Lexer's
// methods calling Tokenizer's on (*Tokenizer)(l); singleflight's panicError Unwrap (a borrowing comma-ok
// assertion on a field, nil for a non-error value) with errors.Is
// through it; toml's typed[i] = Add(...).(map[string]any) moving out of
// the call's result, and a failing one's panic message.
package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

type Hash [sha256.Size]byte

func NodeHash(left, right Hash) Hash {
	var buf [1 + 2*sha256.Size]byte
	buf[0] = 1
	copy(buf[1:], left[:])
	copy(buf[1+sha256.Size:], right[:])
	return sha256.Sum256(buf[:])
}

type Tokenizer struct {
	input string
	pos   int
}

type Lexer Tokenizer

func NewTokenizer(s string) *Tokenizer { return &Tokenizer{input: s} }

func NewLexer(s string) *Lexer { return (*Lexer)(NewTokenizer(s)) }

func (t *Tokenizer) Next() (string, bool) {
	fs := strings.Fields(t.input)
	if t.pos >= len(fs) {
		return "", false
	}
	t.pos++
	return fs[t.pos-1], true
}

func (t *Tokenizer) Peek() int { return t.pos }

// Next of the Lexer calls the Tokenizer's methods on its receiver
// converted (shlex's (*Tokenizer)(l).Next())
func (l *Lexer) Next() (string, bool) {
	for {
		w, ok := (*Tokenizer)(l).Next()
		if !ok || w != "-" {
			return w, ok
		}
	}
}

func (l *Lexer) At() int { return (*Tokenizer)(l).Peek() }

type panicError struct {
	value any
	stack []byte
}

func (p *panicError) Error() string { return fmt.Sprintf("%v", p.value) }

func (p *panicError) Unwrap() error {
	err, ok := p.value.(error)
	if !ok {
		return nil
	}
	return err
}

var errBase = errors.New("base")

func Add(key string, v any) any {
	if key == "bad" {
		return 3
	}
	m := map[string]any{"k": v}
	return m
}

func main() {
	var a, b Hash
	a[0] = 1
	h := NodeHash(a, b)
	fmt.Printf("%x\n", h[:4])
	l := NewLexer("a - b  c")
	for {
		w, ok := l.Next()
		if !ok {
			break
		}
		fmt.Println(w, l.At())
	}
	p := &panicError{value: errBase}
	fmt.Println(errors.Is(p, errBase), p.Unwrap() != nil, p.Error())
	q := &panicError{value: 42}
	fmt.Println(q.Unwrap() == nil, q.Error())
	typed := make([]map[string]any, 2)
	for i := range typed {
		typed[i] = Add("", i).(map[string]any)
	}
	fmt.Println(len(typed), typed[1]["k"])
	defer func() { fmt.Println("recovered:", recover()) }()
	_ = Add("bad", 0).(map[string]any)
}
