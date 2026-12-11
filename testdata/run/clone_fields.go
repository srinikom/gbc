// gocompat
package main

// //gbc:clone on struct fields and types (docs/design/0073-borrowing-
// struct-shapes.md decisions 1 (A) and 2, M97 T1): each store of borrowed
// data (a sub-slice, a slice parameter, another value's field) into a
// marked slice field is a copy, so the struct owns its data and can be
// boxed, returned, passed to callbacks, kept in slices, in another
// struct and in interfaces. Three corpus shapes: blackfriday's Node
// (Literal from a parameter and from a sub-slice of the parent's content,
// which is then set to nil), yaml.v3's event (three marked []byte fields,
// the event a field of the parser and kept in a []event), and modfile's
// Line (Token from tokens[1:] and from another line's Token[:1], lines
// in a []Expr, a token written in place). Nothing is written through
// the source after a store, so GBC prints what Go prints. A Res with a
// destructor rides along each tree; the counter stays 0 while the trees
// live (go run never calls Drop), and the leak check covers their
// destruction on normal return, early exit and panic.

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

// blackfriday's Node

type Node struct {
	Type int
	//gbc:clone
	Literal []byte
	//gbc:clone
	content  []byte
	children []*Node
	res      *Res
}

func NewNode(typ int) *Node { return &Node{Type: typ} }

// text: Literal set from a parameter
func text(s []byte) *Node {
	n := NewNode(1)
	n.Literal = s
	return n
}

// block: content set from a sub-slice of the input
func block(data []byte, beg, end int) *Node {
	n := NewNode(0)
	n.content = data[beg:end]
	n.res = &Res{name: "block"}
	return n
}

// inline: the children borrow their parent's content in Go; the parent's
// content is then dropped (markdown.go:413)
func inline(parent *Node) {
	for i := 0; i+2 <= len(parent.content); i += 2 {
		parent.children = append(parent.children, text(parent.content[i:i+2]))
	}
	first := NewNode(2)
	first.Literal = parent.content[:1]
	parent.children = append(parent.children, first)
	parent.content = nil
}

//gbc:param visit=func(ref)
func (n *Node) Walk(visit func(n *Node)) {
	visit(n)
	for _, c := range n.children {
		c.Walk(visit)
	}
}

func parse(data []byte) []*Node {
	var out []*Node
	for beg := 0; beg < len(data); {
		end := strings.IndexByte(string(data[beg:]), '\n')
		if end < 0 {
			end = len(data) - beg
		}
		b := block(data, beg, beg+end)
		inline(b)
		out = append(out, b)
		beg += end + 1
	}
	return out
}

// parseLimit returns early when a block is too long: the blocks built so
// far are destroyed
func parseLimit(data []byte, max int) ([]*Node, error) {
	nodes := parse(data)
	for i := range nodes {
		if len(nodes[i].children) > max {
			return nil, errors.New("block too long")
		}
	}
	return nodes, nil
}

// parsePanic panics after building the tree
func parsePanic(data []byte) (n int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	nodes := parse(data)
	n = len(nodes)
	panic("parse failed")
}

// yaml.v3's event

//gbc:clone
type event struct {
	typ    int
	value  []byte
	anchor []byte
	tag    []byte
}

type parser struct {
	input []byte
	pos   int
	event event
}

// next fills the parser's event with sub-slices of its input
func (p *parser) next() bool {
	if p.pos >= len(p.input) {
		return false
	}
	end := strings.IndexByte(string(p.input[p.pos:]), ' ')
	if end < 0 {
		end = len(p.input) - p.pos
	}
	tok := p.input[p.pos : p.pos+end]
	p.event = event{typ: 1, value: tok}
	if len(tok) > 0 && tok[0] == '&' {
		p.event.anchor = tok[1:]
		p.event.value = nil
	}
	if len(tok) > 1 && tok[0] == '!' {
		p.event.tag = tok[:2]
	}
	p.pos += end + 1
	return true
}

type emitter struct {
	events []event
}

func (e *emitter) emit(ev event) { e.events = append(e.events, ev) }

// modfile's Line

type Expr interface {
	Span() int
}

type Line struct {
	//gbc:clone
	Token []string
	Start int
}

func (l *Line) Span() int { return len(l.Token) }

type LineBlock struct {
	//gbc:clone
	Token []string
	Line  []*Line
}

func (b *LineBlock) Span() int { return len(b.Token) + len(b.Line) }

func parseLine(tokens []string, start int) *Line {
	return &Line{Token: tokens, Start: start}
}

func parseFile(text string) []Expr {
	var stmts []Expr
	for i, l := range strings.Split(text, "\n") {
		tokens := strings.Fields(l)
		if len(tokens) == 0 {
			continue
		}
		if tokens[0] == "block" {
			stmt := &Line{Token: tokens[1:], Start: i}
			blk := &LineBlock{Token: stmt.Token[:1]}
			stmt.Token = stmt.Token[1:]
			blk.Line = append(blk.Line, stmt)
			stmts = append(stmts, blk)
			continue
		}
		stmts = append(stmts, parseLine(tokens, i))
	}
	return stmts
}

func setVersion(line *Line, v string) {
	line.Token[1] = v
}

func main() {
	input := []byte("abcd\nxyz")
	nodes := parse(input)
	var lits []string
	for _, n := range nodes {
		n.Walk(func(m *Node) {
			lits = append(lits, fmt.Sprintf("%d:%s", m.Type, m.Literal))
		})
	}
	fmt.Println(lits, len(nodes[0].content) == 0, nodes[0].content == nil)
	fmt.Println("drops:", drops.Load())

	if _, err := parseLimit([]byte("abcdefgh\nab"), 3); err != nil {
		fmt.Println("error:", err)
	}
	fmt.Println(parsePanic([]byte("ab\ncd")))

	p := &parser{input: []byte("key &anchor !!str value")}
	var em emitter
	for p.next() {
		// the event is copied out of the parser (Go copies the struct,
		// sharing its slices)
		//gbc:clone
		ev := p.event
		em.emit(ev)
	}
	for _, ev := range em.events {
		fmt.Printf("%q %q %q|", ev.value, ev.anchor, ev.tag)
	}
	fmt.Println(len(em.events), string(p.event.value))

	stmts := parseFile("module example.com/m\nblock require x v1.0.0\ngo 1.22")
	total := 0
	for _, s := range stmts {
		total += s.Span()
		switch x := s.(type) {
		case *Line:
			fmt.Println("line", x.Start, x.Token)
		case *LineBlock:
			setVersion(x.Line[0], "v1.2.0")
			fmt.Println("block", x.Token, x.Line[0].Token)
		}
	}
	fmt.Println(total)
}
