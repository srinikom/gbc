package main

// Self-referential slice fields as offsets (M68 T9,
// docs/design/0052-owning-struct-fields.md decision 7): a slice field
// only ever assigned sub-slices of an array field of the same struct
// becomes two offsets into that array. The shapes of encoding/base32's
// decoder (fill, copy out, re-slice) and compress/lzw's Reader (a write
// index, flush into toRead).

import (
	"fmt"
	"os"
)

// base32's decoder: out is leftover decoded output in outbuf.
type decoder struct {
	n      int
	out    []byte // leftover decoded output
	outbuf [8]byte
}

func newDecoder() *decoder { return &decoder{} }

// fill decodes the next chunk into outbuf and leaves it in out.
func (d *decoder) fill(k int) {
	for i := 0; i < k; i++ {
		d.outbuf[i] = byte('a' + d.n%26)
		d.n++
	}
	d.out = d.outbuf[0:k]
}

func (d *decoder) Read(p []byte) int {
	if len(d.out) == 0 {
		d.fill(5)
	}
	n := copy(p, d.out)
	d.out = d.out[n:]
	if len(d.out) == 0 {
		d.out = nil
	}
	return n
}

// lzw's Reader: output accumulates up to o, then flushes into toRead.
type Reader struct {
	output [16]byte
	o      int
	toRead []byte
	sum    int
}

func (r *Reader) decode(s string) {
	for i := 0; i < len(s); i++ {
		r.output[r.o] = s[i]
		r.o++
	}
	r.toRead = r.output[:r.o]
	r.o = 0
}

func (r *Reader) Read(b []byte) int {
	n := copy(b, r.toRead)
	r.toRead = r.toRead[n:]
	return n
}

// peek reads through the field: an index, a range, a sub-slice.
func (r *Reader) peek() string {
	if len(r.toRead) == 0 {
		return ""
	}
	for _, c := range r.toRead {
		r.sum += int(c)
	}
	return string(r.toRead[1:]) + string(r.toRead[0])
}

// at indexes past the end: Go's panic is kept.
func (r *Reader) at(i int) byte { return r.toRead[i] }

// setOut and skip store out-of-range offsets: Go's bounds checks panic
// before the field changes.
func (d *decoder) setOut(lo, hi int) { d.out = d.outbuf[lo:hi] }
func (d *decoder) skip(n int)        { d.out = d.out[n:] }

func try(what string, f func()) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Println(what, "panicked")
		}
	}()
	f()
}

func main() {
	e := newDecoder()
	e.setOut(2, 6)
	try("setOut(5, 9)", func() { e.setOut(5, 9) })
	try("setOut(4, 3)", func() { e.setOut(4, 3) })
	fmt.Println(len(e.out))
	try("skip(5)", func() { e.skip(5) })
	e.skip(3)
	fmt.Println(len(e.out))
	try("index", func() { e.out[1] = 1 })
	e.out[0] = 'z'
	fmt.Println(string(e.out), e.outbuf[5])
	// a sub-slice written in place, as the views above are: mut(...)
	var a [4]byte
	a[1:3][0] = 5
	a[2:][1]++
	fmt.Println(a)
	d := newDecoder()
	p := make([]byte, 3)
	for i := 0; i < 4; i++ {
		n := d.Read(p)
		fmt.Println(n, string(p[:n]), len(d.out))
	}
	var r Reader
	r.decode("hello")
	fmt.Println(r.peek(), r.sum)
	b := make([]byte, 2)
	for {
		n := r.Read(b)
		if n == 0 {
			break
		}
		fmt.Println(string(b[:n]), len(r.toRead))
	}
	r.decode("xy")
	fmt.Println(r.at(1))
	if len(os.Args) > 0 {
		fmt.Println(r.at(5))
	}
}
