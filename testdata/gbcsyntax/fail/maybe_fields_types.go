//go:build gbc

package main

// Maybe-owned fields (docs/design/0052-owning-struct-fields.md decision
// 4b): type errors (the borrow checker's cases are in maybe_fields.go).

type Img[a lifetime] struct {
	pix    mutmaybe[byte, a]
	stride int
}

type RO[a lifetime] struct {
	data maybe[int, a]
}

func mutOfMaybe(xs view[int]) {
	r := RO{data: xs}
	_ = mut(r.data[:]) // ERROR mutability "cannot borrow elements of r.data as mutable: it is a read-only maybe[int, a]"
}

// a shared view cannot become a mutmaybe's borrowed state
func sharedIntoMutMaybe(buf []byte) {
	m := Img{pix: buf[:]} // ERROR type "cannot use buf[:] (type view[uint8]) as type mutmaybe[uint8, a]"
	_ = m
}

func borrowField(m ref[Img]) {
	_ = &m.pix // ERROR type "cannot borrow mutmaybe[uint8, a] field m.pix itself"
}

func maybeCall() {
	_ = maybe(1) // ERROR type "maybe[T, a] is a field type"
}

// maybe is a field type only
func local(xs view[int]) {
	var d maybe[int, a] // ERROR unsupported "maybe[T, a] can only be the type of a field of a borrowing struct"
	_ = d
}

type Plain struct {
	f maybe[int, a] // ERROR unsupported "maybe[T, a] can only be the type of a field of a borrowing struct"
}

type Strs[a lifetime] struct {
	s maybe[string, a] // ERROR unsupported "the element type must not need destruction"
}

type Nested[a lifetime] struct {
	n []maybe[int, a] // ERROR unsupported "maybe[T, a] can only be the type of a field of a borrowing struct"
}

func main() {}
