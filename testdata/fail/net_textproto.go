package main

// Rejected uses of net/textproto (docs/design/0069-net-extras.md
// decision 2): a Reader owns the bufio.Reader it is given, which
// borrows its source.

import (
	"bufio"
	"fmt"
	"net/textproto"
	"strings"
)

// The bufio.Reader moved into the textproto.Reader.
func useAfterHandOver(s string) {
	sr := strings.NewReader(s)
	br := bufio.NewReader(sr)
	tp := textproto.NewReader(br)
	line, _ := tp.ReadLine()
	fmt.Println(line)
	rest, _ := br.ReadString('\n') // ERROR move "br is used after it was moved"
	fmt.Println(rest)
}

// A textproto.Reader cannot outlive the source its bufio.Reader borrows.
func leakReader(s string) *textproto.Reader {
	sr := strings.NewReader(s)
	return textproto.NewReader(bufio.NewReader(sr)) // ERROR lifetime "cannot return a reference to local variable sr"
}

func main() {
	useAfterHandOver("a\nb\n")
	leakReader("x")
}
