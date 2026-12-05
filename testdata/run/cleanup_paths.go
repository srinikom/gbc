package main

// Cleanup on every path: conditional moves of Drop values in a loop,
// moves out of a box, a value receiver consuming a box's contents
// (//gbc:recv own, M57; in GBC syntax until then), discarded tuple
// results, temporaries in conditions and switch tags, early returns
// from nested loops, overwritten elements and reassigned moved-from
// variables. Go never calls Drop: the golden has the destructor lines.

import "fmt"

type R struct {
	Name string
	Buf  []int
}

//gbc:drop
func (r *R) Drop() { fmt.Println("drop", r.Name) }

func mk(name string) R { return R{Name: name, Buf: []int{1, 2, 3}} }

//gbc:param r=own
func sink(r R) { fmt.Println("sink", r.Name) }

type Doc struct {
	Title string
	Body  []string
}

//gbc:recv own
func (d Doc) Consume() int { return len(d.Body) }

func pair() (string, []int) { return "pair", []int{4, 5} }

func describe(d *Doc) string { return d.Title + "!" }

func nested(limit int) int {
	outer := mk("outer")
	for i := 0; i < 3; i++ {
		inner := mk(fmt.Sprintf("inner%d", i))
		for j := 0; j < 3; j++ {
			tmp := mk(fmt.Sprintf("tmp%d%d", i, j))
			if i*3+j == limit {
				return len(outer.Buf) + len(inner.Buf) + len(tmp.Buf)
			}
		}
	}
	return -1
}

func main() {
	// conditional moves of Drop values in a loop
	for i := 0; i < 4; i++ {
		r := mk(fmt.Sprint("loop", i))
		if i%2 == 0 {
			sink(r)
		}
	}
	// a move out of a box; the rest is freed with the box
	b := &Doc{Title: "boxed", Body: []string{"x", "y"}}
	title := b.Title
	fmt.Println(title, len(b.Body))
	// a consuming value receiver through a box moves the contents out
	c := &Doc{Title: "c", Body: []string{"1"}}
	fmt.Println(c.Consume())
	// tuple results with discarded owned parts
	_, xs := pair()
	s, _ := pair()
	fmt.Println(s, xs)
	// temporaries in short-circuit conditions and switch tags
	d := Doc{Title: "doc"}
	if describe(&d) == "doc!" && fmt.Sprint(1) == "1" {
		fmt.Println("both")
	}
	switch fmt.Sprintf("%d", 2) {
	case "1":
		fmt.Println("one")
	case "2":
		fmt.Println("two")
	}
	// early return from nested loops destroys every live value once
	fmt.Println(nested(4))
	// overwrite elements of a slice of Drop values
	rs := []R{mk("e0"), mk("e1")}
	rs[0] = mk("e0b")
	fmt.Println(len(rs))
	// reassigning a moved-from field and variable
	p := Doc{Title: "p", Body: []string{"q"}}
	//gbc:take
	body := p.Body // a partial move of p (Go shares the elements)
	p.Body = []string{"new"}
	fmt.Println(p, body)
	q := p
	p = Doc{Title: "fresh"}
	fmt.Println(q.Title, p.Title)
}
