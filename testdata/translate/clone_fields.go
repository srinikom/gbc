// //gbc:clone on fields and types (M97 T1, docs/design/0073-borrowing-
// struct-shapes.md decisions 1 (A) and 2): every store of borrowed data
// into a marked field becomes clone(...); owned values move in and an
// in-place re-slice stays; the structs own their data, so they are
// boxed, returned, kept in a slice and in an interface (B1, B3, B4).
package main

import "fmt"

type Node struct {
	//gbc:clone
	Literal []byte
	Type    int
}

func text(s []byte) *Node { // B1: a box returned
	n := &Node{Type: 1}
	n.Literal = s
	return n
}

//gbc:clone
type event struct {
	value []byte
	tag   []byte
}

type parser struct {
	events []event // B3: in a slice
	last   event   // B3: a field of another struct
}

func (p *parser) add(input []byte, i int) {
	ev := event{value: input[i:], tag: []byte("!")}
	p.events = append(p.events, ev)
	p.last.value = input[:i]
	rest := input[i+1:]
	p.last.tag = rest // a local view: copied by the repair (M97 T2)
	p.last.value = p.last.value[:1] // in place
}

type Expr interface{ Span() int }

type Line struct {
	//gbc:clone
	Token []string
}

func (l *Line) Span() int { return len(l.Token) }

func main() {
	data := []byte("hello")
	n := text(data[1:3])
	var p parser
	p.add(data, 2)
	toks := []string{"require", "x", "v1"}
	var stmts []Expr
	stmts = append(stmts, &Line{Token: toks[1:]}) // B4: in an interface
	fmt.Println(string(n.Literal), len(p.events), string(p.events[0].value), string(p.last.value), string(p.last.tag), stmts[0].Span(), len(toks))
}
