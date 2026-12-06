package main

// Rejected uses of mime/multipart (docs/design/0069-net-extras.md
// decisions 3 and 4): a Writer borrows its stream and a Reader its
// source until their last use.

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"strings"
)

// The stream moved while the multipart.Writer still borrows it.
func moveWhileWriting() {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("a", "1")
	saved := buf // ERROR borrow "cannot move out of buf because it is borrowed"
	mw.Close()
	fmt.Println(saved.Len())
}

// A multipart.Reader cannot outlive the source it borrows.
func leakReader(s string) *multipart.Reader {
	sr := strings.NewReader(s)
	return multipart.NewReader(sr, "b") // ERROR lifetime "cannot return a reference to local variable sr"
}

func main() {
	moveWhileWriting()
	leakReader("x")
}
