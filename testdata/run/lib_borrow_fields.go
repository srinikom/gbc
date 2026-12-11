// gocompat
package main

// Library borrowing structs as fields (docs/design/0073-borrowing-struct-
// shapes.md decision 4, B7, M97 T6): a struct field of type bufio.Reader
// (google/shlex's Tokenizer, built with *bufio.NewReader(r)) or
// *bufio.Reader makes the struct a borrowing struct with the reader's
// lifetime, Tokenizer[a] { input bufio.Reader[a] }, and the constructor's
// io.Reader parameter ref[io.Reader, a]. The reader the tokenizer reads
// is a local in each function. A Res with a destructor rides in each
// tokenizer; the counter is read while they live (0: go run never calls
// Drop), and the leak check covers their destruction on normal return,
// early exit (firstWord) and panic (mustWords).

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

// shlex's shape: the reader held by value

type Tokenizer struct {
	input bufio.Reader
	res   *Res
	count int
}

func NewTokenizer(r io.Reader) *Tokenizer {
	input := bufio.NewReader(r)
	return &Tokenizer{input: *input, res: &Res{name: "tok"}}
}

// Next returns the next space-separated word ("" at the end).
func (t *Tokenizer) Next() (string, error) {
	var word []byte
	for {
		b, err := t.input.ReadByte()
		if err == io.EOF {
			if len(word) > 0 {
				t.count++
			}
			return string(word), nil
		}
		if err != nil {
			return "", err
		}
		if b == ' ' {
			if len(word) > 0 {
				t.count++
				return string(word), nil
			}
			continue
		}
		word = append(word, b)
	}
}

// the *bufio.Reader variant

type Lines struct {
	in   *bufio.Reader
	n    int
	last string
}

func NewLines(r io.Reader) *Lines {
	return &Lines{in: bufio.NewReader(r)}
}

func (l *Lines) Line() bool {
	s, err := l.in.ReadString('\n')
	if s == "" && err != nil {
		return false
	}
	l.n++
	l.last = strings.TrimSuffix(s, "\n")
	return true
}

func words(s string) []string {
	r := strings.NewReader(s)
	t := NewTokenizer(r)
	var out []string
	for {
		w, err := t.Next()
		if err != nil || w == "" {
			break
		}
		out = append(out, w)
	}
	fmt.Println("count:", t.count, "drops:", drops.Load())
	return out
}

// firstWord stops early, with the tokenizer and its reader live.
func firstWord(s string, min int) string {
	r := strings.NewReader(s)
	t := NewTokenizer(r)
	for {
		w, _ := t.Next()
		if w == "" {
			return "-"
		}
		if len(w) >= min {
			return w
		}
	}
}

func mustWords(s string, n int) (out []string, msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint("recovered: ", r)
		}
	}()
	r := strings.NewReader(s)
	t := NewTokenizer(r)
	for i := 0; i < n; i++ {
		w, _ := t.Next()
		if w == "" {
			panic(fmt.Sprintf("only %d words", t.count))
		}
		out = append(out, w)
	}
	return out, "ok"
}

func main() {
	fmt.Println(words("go  run  the tests"))
	fmt.Println(firstWord("a bb ccc dddd", 3), firstWord("a b", 3))
	fmt.Println(mustWords("one two three", 2))
	fmt.Println(mustWords("one", 2))

	src := strings.NewReader("alpha\nbeta\ngamma")
	l := NewLines(src)
	for l.Line() {
		fmt.Println(l.n, l.last)
	}
	fmt.Println("lines:", l.n)
}
