package main

// Borrowing structs with Drop: destruction runs at scope exit on every
// path, after the data it borrows is still valid (docs/design/0008).

import "fmt"

type Log struct {
	lines []string
}

func (l mut[Log]) add(s string) { l.lines = append(l.lines, s) }

// Guard borrows the log mutably and records its own destruction.
type Guard[a lifetime] struct {
	name string
	log  mut[Log, a]
}

func (g mut[Guard[a]]) Drop() { g.log.add("drop " + g.name) }

func (g mut[Guard[a]]) Note(s string) { g.log.add(g.name + ": " + s) }

// Owned resource inside a borrowing struct: freed with it.
type Span[a lifetime] struct {
	label string
	data  view[int, a]
}

func sum[a lifetime](s ref[Span[a]]) int {
	t := 0
	for _, v := range s.data {
		t += v
	}
	return t
}

func early(log mut[Log], stop bool) int {
	g := Guard{name: "early", log: log}
	g.Note("start")
	if stop {
		return 1 // g is destroyed here
	}
	g.Note("end")
	return 2
}

func loop(log mut[Log]) {
	for i := 0; i < 3; i++ {
		g := Guard{name: fmt.Sprint("iter", i), log: mut(*log)}
		if i == 1 {
			continue
		}
		g.Note("body")
	}
}

func main() {
	var log Log
	{
		g1 := Guard{name: "outer", log: mut(log)}
		g1.Note("hello")
	}
	log.add("between")
	early(mut(log), true)
	early(mut(log), false)
	loop(mut(log))
	for i := range log.lines {
		fmt.Println(log.lines[i])
	}

	xs := []int{1, 2, 3, 4}
	s := Span{label: "first half", data: xs[:2]}
	t := Span{label: clone(s.label) + "?", data: xs[2:]}
	fmt.Println(s.label, sum(&s), t.label, sum(&t))
}
