package main

// Ownership and borrowing across packages (docs/design/0013-packages.md):
// signatures from other packages are checked at every call, borrowing
// structs and lifetime-annotated functions work unchanged, and two
// packages with the same name coexist.

import (
	"fmt"

	autil "example.com/ownership/a/util"
	butil "example.com/ownership/b/util"
	"example.com/ownership/text"
)

type counter struct {
	n   int
	buf []string
}

func (c mut[counter]) Put(s string) { c.buf = append(c.buf, s); c.n++ }
func (c mut[counter]) Flush() int {
	n := len(c.buf)
	c.buf = nil
	return n
}

func main() {
	d := text.NewDoc("notes")
	d.Add("alpha")
	d.Add("be")
	d.Add("gamma!")
	fmt.Println(d.Title, d.Len(), *d.Line(2))

	x, y := "short", "longer one"
	fmt.Println(*text.Longer(&x, &y))

	cur := text.Open(&d)
	first := cur.Next()
	for !cur.Done() {
		fmt.Println("line:", *cur.Next())
	}
	fmt.Println("first:", *first) // the line borrows d, not the cursor

	var s text.Sink = &counter{}
	fmt.Println("emitted", text.Emit(&d, mut(s)))

	suffix := "?"
	text.Apply(mut(d), func(s string) string { return s + suffix })
	fmt.Println(*d.Line(0), *d.Line(1))

	e := text.NewDoc("moved")
	e.Add("x")
	fmt.Println("consumed", text.Consume(e))

	fmt.Println(autil.Name(), butil.Name(), autil.T{V: 3}.Get(), butil.T{V: "s"}.Get())
}
