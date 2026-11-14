// Package text exercises ownership across a package boundary: functions
// that move, borrow and return borrows; a borrowing struct; a type with a
// destructor; an interface implemented in another package; closures.
package text

import "fmt"

// Doc owns its lines and reports its destruction.
type Doc struct {
	Title string
	lines []string
}

func NewDoc(title string) Doc { return Doc{Title: title} }

func (d mut[Doc]) Add(line string) { d.lines = append(d.lines, line) }

func (d ref[Doc]) Len() int { return len(d.lines) }

func (d ref[Doc]) Line(i int) ref[string] { return &d.lines[i] }

func (d mut[Doc]) Drop() { fmt.Println("drop doc", d.Title, len(d.lines)) }

// Longer returns whichever argument is longer: the result borrows both.
func Longer[a lifetime](x ref[string, a], y ref[string, a]) ref[string, a] {
	if len(*x) >= len(*y) {
		return x
	}
	return y
}

// Cursor borrows a Doc.
type Cursor[a lifetime] struct {
	doc ref[Doc, a]
	pos int
}

func Open[a lifetime](d ref[Doc, a]) Cursor[a] { return Cursor{doc: d} }

func (c ref[Cursor[a]]) Done() bool { return c.pos >= len(c.doc.lines) }

func (c mut[Cursor[a]]) Next() ref[string, a] {
	c.pos++
	return &c.doc.lines[c.pos-1]
}

// Sink is implemented by callers.
type Sink interface {
	Put(_ mut, s string)
	Flush(mut) int
}

func Emit(d ref[Doc], s mut[Sink]) int {
	for i := range d.lines {
		s.Put(clone(d.lines[i]))
	}
	return s.Flush()
}

// Apply calls f on every line.
func Apply(d mut[Doc], f func(s string) string) {
	for i := range d.lines {
		d.lines[i] = f(clone(d.lines[i]))
	}
}

// Consume takes ownership: the doc is destroyed when Consume returns.
func Consume(d Doc) int { return len(d.lines) }
