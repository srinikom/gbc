// An interface field of a //gbc:borrows struct borrows the caller's
// value (M70 T5): the value cannot be replaced while the struct is used.
package main

import (
	"bytes"
	"fmt"
	"io"
)

//gbc:borrows
type lineWriter struct {
	out io.Writer
	buf []byte
}

func newLineWriter(w io.Writer) *lineWriter {
	return &lineWriter{out: w}
}

func (l *lineWriter) flush() error {
	_, err := l.out.Write(l.buf)
	return err
}

func main() {
	var b bytes.Buffer
	lw := newLineWriter(&b)
	b = bytes.Buffer{} // CANNOT "cannot assign to b because it is borrowed"
	fmt.Println(lw.flush())
}
