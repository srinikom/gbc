//go:build gbc

package main

// Split from fail/embed.go (M53 T6): a borrowing struct embedded in
// another borrowing struct. In Go input a //gbc:borrows struct cannot be
// a field of another struct (the translator's own error, also with
// //gbc:borrows on both).

type Span[a lifetime] struct {
	s ref[string, a]
}

type Labeled[a lifetime] struct {
	Span[a]
	n int
}

func escape() Labeled {
	str := "x"
	return Labeled{Span{&str}, 1} // ERROR lifetime "cannot return a reference to local variable str"
}

func main() {
	_ = escape()
}
