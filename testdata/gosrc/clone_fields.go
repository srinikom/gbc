// //gbc:clone on a field and on a type (M97 T1, docs/design/0073-
// borrowing-struct-shapes.md decisions 1 (A) and 2): every borrowed
// slice stored into a marked field is copied, so the structs own their
// data and can be returned as boxes. The copies are not shared with
// their source: a write to the source (or the field) after the store is
// seen by both in Go and by one in GBC, the class 2 difference the
// directive acknowledges (TestCloneFields checks both outputs; the
// program is rejected without the directives).
//
// go run prints:
//
//	Xe Xe
//	[Y c] [a Y c]
//	[7] [7 0]
//
// gbc prints (clone_fields.out):
//
//	he Xe
//	[Y c] [a b c]
//	[7] [0 0]
package main

import "fmt"

type Node struct {
	//gbc:clone
	Literal []byte
}

func text(s []byte) *Node {
	n := &Node{}
	n.Literal = s
	return n
}

//gbc:clone
type Line struct {
	Token []string
	n     int
}

func newLine(tokens []string) *Line { return &Line{Token: tokens[1:]} }

type Buf struct {
	//gbc:clone
	vals []int
}

func main() {
	// the source written after the store
	data := []byte("hello")
	n := text(data[0:2])
	data[0] = 'X'
	fmt.Println(string(n.Literal), string(data[0:2]))

	// the field written after the store
	toks := []string{"a", "b", "c"}
	l := newLine(toks)
	l.Token[0] = "Y"
	fmt.Println(l.Token, toks)

	// an append into the spare capacity of a stored sub-slice: Go
	// overwrites the source's next element, the copy has no spare
	// capacity
	src := []int{0, 0}
	b := &Buf{vals: src[:0]}
	b.vals = append(b.vals, 7)
	fmt.Println(b.vals, src)
}
