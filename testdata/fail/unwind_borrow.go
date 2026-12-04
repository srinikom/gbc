package main

// Every point that may panic is an exit of its function (an unwind edge
// to the code that runs deferred calls and destroys locals), so deferred
// literals and destructors must find their data valid there too
// (docs/design/0009-panics.md).

import "fmt"

//gbc:param p=own
func take(p *int) {}

func work(s string) { fmt.Println(s) }

//gbc:param s=own
func movedBeforeCall(s string) {
	defer func() { fmt.Println(s) }() // ERROR move "use of moved value: s"
	//gbc:move
	t := s
	work(t)
}

// take may panic after b moved into it: the deferred literal could then
// see the moved value, even though b is reinitialized afterwards.
func reinitialized(b *int, xs []int) int {
	defer func() { fmt.Println(*b) }() // ERROR move "use of moved value: b"
	//gbc:move
	take(b)
	b = new(int)
	return xs[3]
}

// No panic point follows the move, but the deferred call runs after the
// return statement moved s (the rule for normal exits).
//
//gbc:param s=own
func movedAtReturn(s string) string {
	defer func() { fmt.Println(s) }() // ERROR move "use of moved value: s"
	//gbc:move
	return s
}

//gbc:borrows
type Span struct{ v []int }

//gbc:drop
func (s *Span) Drop() { fmt.Println(len(s.v)) }

// sp is destroyed on the unwind path of the panic below, which reads xs.
func dropOnUnwind() {
	xs := []int{1, 2}
	sp := Span{v: xs[:]}
	xs[0] = 9 // ERROR borrow "cannot assign to xs[_] because it is borrowed"
	_ = sp
}

// Not an error: sp's scope ended before the later panic points.
func scopeEnded() {
	xs := []int{1, 2}
	{
		sp := Span{v: xs[:]}
		_ = sp
	}
	xs = append(xs, 3)
	fmt.Println(xs[5])
}

func main() {}
