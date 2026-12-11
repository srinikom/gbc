// Library borrowing structs as fields (docs/design/0073-borrowing-
// struct-shapes.md decision 4, B7, M97 T6): a field of type bufio.Reader
// or *bufio.Reader makes its struct Tokenizer[a lifetime] with the field
// bufio.Reader[a]; the constructor's io.Reader parameter becomes
// ref[io.Reader, a] and Go's *bufio.NewReader(r) is the GBC value. A
// bufio.Writer field over os.Stdout borrows the static writer.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

type Tokenizer struct {
	input bufio.Reader
	count int
}

func NewTokenizer(r io.Reader) *Tokenizer {
	return &Tokenizer{input: *bufio.NewReader(r)}
}

func (t *Tokenizer) Next() (byte, error) {
	t.count++
	return t.input.ReadByte()
}

type Lines struct {
	in *bufio.Reader
	n  int
}

func NewLines(r io.Reader) *Lines {
	in := bufio.NewReader(r)
	return &Lines{in: in}
}

func (l *Lines) Line() (string, bool) {
	s, err := l.in.ReadString('\n')
	if s == "" && err != nil {
		return "", false
	}
	l.n++
	return strings.TrimSuffix(s, "\n"), true
}

type out struct {
	w     *bufio.Writer
	lines int
}

func (o *out) say(s string) {
	o.w.WriteString(s + "\n")
	o.lines++
}

func main() {
	r := strings.NewReader("ab")
	t := NewTokenizer(r)
	b, _ := t.Next()
	c, _ := t.Next()
	_, err := t.Next()
	fmt.Println(b, c, err, t.count)

	src := strings.NewReader("one\ntwo")
	l := NewLines(src)
	for {
		s, ok := l.Line()
		if !ok {
			break
		}
		fmt.Println(l.n, s)
	}

	o := &out{w: bufio.NewWriter(os.Stdout)}
	o.say("buffered")
	o.say("lines")
	o.w.Flush()
	fmt.Println(o.lines)
}
