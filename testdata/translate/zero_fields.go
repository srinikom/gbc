package main

// Empty views and definite initialization (M68 T1,
// docs/design/0052-owning-struct-fields.md decisions 1, 2): read-only
// slice fields left unset in literals and by var w window are empty
// views (Go's nil slices: length 0, nothing to write), and var c cursor
// with a pointer field is built from the field assignments right after
// it, which are evaluated in source order.

import "fmt"

type Config struct{ limit int }

type event struct {
	kind   int
	anchor []byte
	tag    []byte
	value  []byte
}

func (e *event) show() {
	fmt.Println(e.kind, string(e.anchor), string(e.tag), string(e.value), len(e.anchor), len(e.tag))
}

type cursor struct {
	src []byte
	cfg *Config
	pos int
}

func (c *cursor) next() byte {
	b := c.src[c.pos]
	c.pos++
	return b
}

type window struct {
	data []int
	n    int
}

func trace(s string, v int) int {
	fmt.Println("eval", s)
	return v
}

func main() {
	tok := []byte("&anchor value")
	e := event{kind: 1, value: tok[8:]}
	e.show()
	f := event{kind: 2, anchor: tok[1:7], tag: tok[:0]}
	f.show()
	g := event{}
	g.kind = 3
	g.show()

	var w window
	fmt.Println(len(w.data), w.n)
	nums := []int{1, 2, 3}
	w.data = nums[1:]
	fmt.Println(len(w.data), w.data[0])

	cfg := Config{limit: 5}
	var c cursor
	c.cfg = &cfg
	c.pos = trace("pos", 1)
	c.src = tok[trace("lo", 0):trace("hi", 7)]
	fmt.Println(string(c.next()), string(c.next()), c.cfg.limit)
}
