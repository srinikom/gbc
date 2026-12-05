package main

// Owning stores at constructions that stay local (M68 T3,
// docs/design/0052-owning-struct-fields.md decision 4a), in the shape of
// encoding/binary: one decoder is built over a fresh buffer it fills, one
// over a caller's buffer; the fresh buffer is hoisted into a local the
// field borrows. encoder is declared from coder, as in encoding/binary,
// and gets coder's field list.

import (
	"fmt"
	"strings"
)

type decoder struct {
	buf    []byte
	offset int
}

func (d *decoder) uint16() uint16 {
	x := uint16(d.buf[d.offset])<<8 | uint16(d.buf[d.offset+1])
	d.offset += 2
	return x
}

func fill(dst, src []byte) int { return copy(dst, src) }

// read decodes n big-endian uint16s from r into a fresh buffer.
func read(r []byte, n int) []uint16 {
	d := &decoder{buf: make([]byte, 2*n)}
	fill(d.buf, r)
	var out []uint16
	for i := 0; i < n; i++ {
		out = append(out, d.uint16())
	}
	return out
}

// decode decodes from the caller's buffer.
func decode(buf []byte, n int) (uint16, error) {
	if len(buf) < 2*n {
		return 0, fmt.Errorf("short buffer")
	}
	d := &decoder{buf: buf[:2*n]}
	var sum uint16
	for i := 0; i < n; i++ {
		sum += d.uint16()
	}
	return sum, nil
}

type pair struct {
	a *[2]int
	n int
}

func (p *pair) sum() int { return p.a[0] + p.a[1] + p.n }

// local builds one pair over a fresh array (hoisted) and one over a
// local array.
func local() int {
	p := &pair{a: &[2]int{3, 4}, n: 2}
	p.a[1] = 5
	var arr [2]int
	arr[0] = 7
	q := pair{a: &arr, n: 1}
	return p.sum() + q.sum()
}

type coder struct {
	buf    []byte
	offset int
}

type encoder coder

func (e *encoder) uint16(x uint16) {
	e.buf[e.offset] = byte(x >> 8)
	e.buf[e.offset+1] = byte(x)
	e.offset += 2
}

// encode writes into the caller's buffer, or into a fresh one.
func encode(buf []byte, xs []uint16) int {
	e := &encoder{buf: buf[:]}
	for _, x := range xs {
		e.uint16(x)
	}
	f := &encoder{buf: make([]byte, 2*len(xs))}
	for _, x := range xs {
		f.uint16(x + 1)
	}
	return e.offset + int(f.buf[1])
}

func main() {
	fmt.Println(read([]byte{0, 1, 1, 0}, 2))
	s, err := decode([]byte(strings.Repeat("\x00\x02", 3)), 3)
	fmt.Println(s, err)
	fmt.Println(local())
	out := make([]byte, 4)
	n := encode(out, []uint16{258, 3})
	fmt.Println(n, out)
	for i := 0; i < 2; i++ {
		d := decoder{buf: make([]byte, 2)}
		d.buf[1] = byte(i)
		fmt.Println(d.uint16())
	}
}
