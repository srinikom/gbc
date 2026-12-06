// Interface fields of a //gbc:borrows struct (M70 T5): a constructor
// that stores its io.Writer parameter makes the field a borrow of the
// caller's writer, ref[io.Writer, a], as encoding/csv's Writer does.
package main

import (
	"bytes"
	"fmt"
	"io"
)

//gbc:borrows
type lineWriter struct {
	out   io.Writer
	buf   []byte
	lines int
}

func newLineWriter(w io.Writer) *lineWriter {
	return &lineWriter{out: w}
}

func (l *lineWriter) add(s string) {
	l.buf = append(l.buf, s...)
	l.buf = append(l.buf, '\n')
	l.lines++
}

func (l *lineWriter) flush() error {
	_, err := l.out.Write(l.buf)
	l.buf = l.buf[:0]
	return err
}

func main() {
	var b bytes.Buffer
	lw := newLineWriter(&b)
	lw.add("one")
	lw.add("two")
	fmt.Println(lw.flush(), lw.lines)
	lw.add("three")
	fmt.Println(lw.flush(), lw.lines)
	fmt.Printf("%q\n", b.String())
}
