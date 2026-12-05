package main

// Borrowing structs with Drop: destruction runs at scope exit on every
// path, after the data it borrows is still valid (docs/design/0008).

import "fmt"

type Log struct {
	lines []string
}

func (l *Log) add(s string) { l.lines = append(l.lines, s) }

// Guard borrows the log mutably and records its own destruction.
//
//gbc:borrows
type Guard struct {
	name string
	log  *Log
}

// newGuard makes a Guard that borrows log.
//
//gbc:param log=mut
func newGuard(name string, log *Log) Guard { return Guard{name: name, log: log} }

//gbc:drop
func (g *Guard) Drop() { g.log.add("drop " + g.name) }

func (g *Guard) Note(s string) { g.log.add(g.name + ": " + s) }

// Owned resource inside a borrowing struct: freed with it.
type Span struct {
	label string
	data  []int
}

func (s *Span) sum() int {
	t := 0
	for _, v := range s.data {
		t += v
	}
	return t
}

func early(log *Log, stop bool) int {
	g := newGuard("early", log)
	g.Note("start")
	if stop {
		return 1 // g is destroyed here
	}
	g.Note("end")
	return 2
}

func loop(log *Log) {
	for i := 0; i < 3; i++ {
		g := newGuard(fmt.Sprint("iter", i), log)
		if i == 1 {
			continue
		}
		g.Note("body")
	}
}

func main() {
	var log Log
	{
		g1 := Guard{name: "outer", log: &log}
		g1.Note("hello")
	}
	log.add("between")
	early(&log, true)
	early(&log, false)
	loop(&log)
	for i := range log.lines {
		fmt.Println(log.lines[i])
	}

	xs := []int{1, 2, 3, 4}
	s := Span{label: "first half", data: xs[:2]}
	t := Span{label: s.label + "?", data: xs[2:]}
	fmt.Println(s.label, s.sum(), t.label, t.sum())
}
