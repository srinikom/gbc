package main

// Self-referential slice fields (M68 T9,
// docs/design/0052-owning-struct-fields.md decision 7): the shapes whose
// offset translation could behave differently from Go keep the field a
// slice and its rejection. Each case uses its own struct type; the
// rejections reported on the checked output are in
// struct_offsets_check.go.

import "fmt"

// Appended to: Go grows the slice out of the array.
type App struct {
	out    []byte
	outbuf [8]byte
}

func (a *App) fill(n int) { a.out = a.outbuf[:n] } // CANNOT "App.out both owns and borrows its slice"
func (a *App) add(b byte) { a.out = append(a.out, b) }

// Compared with nil: an offset pair has no nil.
type Nil struct {
	out    []byte
	outbuf [8]byte
}

func (z *Nil) fill(n int)  { z.out = z.outbuf[:n] }
func (z *Nil) empty() bool { return z.out == nil } // CANNOT "Nil.out is compared with nil"

func main() {
	a := &App{}
	a.fill(1)
	a.add(2)
	z := &Nil{}
	z.fill(1)
	fmt.Println(len(a.out), z.empty())
}
