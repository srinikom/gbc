package main

// Interface values of borrowing structs (M68 T7,
// docs/design/0052-owning-struct-fields.md decision 6): what keeps a
// rejection. Only a single interface result of a declared function and
// a local `var x I = &S{...}` become I[_]; a box of a borrowing struct
// stored into an interface anywhere else is rejected. Each case has its
// own reader type. The checker's side (a lifetime-free interface
// receiving the value, a buffer written while it lives) is in
// fail/struct_ifaces.go and fail/struct_ifaces_borrow.go.

import "fmt"

type Source interface{ Len() int }

// one of two results
type pairReader struct{ buf []byte }

func (r *pairReader) Len() int { return len(r.buf) }

func pair(b []byte) (Source, error) {
	return &pairReader{buf: b[1:]}, nil // CANNOT "pairReader borrows and cannot be stored in a box (&pairReader{...})"
}

// assigned to an interface variable after its declaration
type lateReader struct{ buf []byte }

func (r *lateReader) Len() int { return len(r.buf) }

func late(b []byte) int {
	var s Source
	s = &lateReader{buf: b[1:]} // CANNOT "lateReader borrows and cannot be stored in a box (&lateReader{...})"
	return s.Len()
}

// passed as an interface argument
type argReader struct{ buf []byte }

func (r *argReader) Len() int { return len(r.buf) }

func size(s Source) int { return s.Len() }

func arg(b []byte) int {
	return size(&argReader{buf: b[1:]}) // CANNOT "argReader borrows and cannot be stored in a box (&argReader{...})"
}

// returned from a function literal
type litReader struct{ buf []byte }

func (r *litReader) Len() int { return len(r.buf) }

func lit(b []byte) int {
	f := func() Source { return &litReader{buf: b[1:]} } // CANNOT "litReader borrows and cannot be stored in a box (&litReader{...})"
	return f().Len()
}

func main() {
	s, _ := pair([]byte{1, 2})
	fmt.Println(s.Len(), late([]byte{1, 2}), arg([]byte{1, 2}), lit([]byte{1, 2}))
}
