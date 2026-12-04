// A //gbc:borrows struct embedded in another //gbc:borrows struct with a
// constructor (M53 T6 regression): the translator crashed in genCtors;
// a borrowing struct cannot be a field of another struct (0025).
package main

import "fmt"

//gbc:borrows
type Span struct {
	s *string
}

//gbc:borrows
type Labeled struct {
	Span // CANNOT "Span borrows and cannot be a field of another struct"
	n    int
}

func escape() Labeled {
	str := "x"
	return Labeled{Span{&str}, 1}
}

func main() { fmt.Println(escape().n) }
