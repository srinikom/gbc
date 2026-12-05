// //gbc:move out of a parameter inferred borrowed (M53 T8 finding): the
// directive asserts a move, and a borrow cannot be moved from, so it is
// an error naming the pin that makes the parameter owned, never a silent
// copy.
package main

import "fmt"

type Point struct {
	X    int
	Name string
}

//gbc:param p=own
func keep(p Point) string { return p.Name }

func size(p Point) int {
	//gbc:move
	c := p // CANNOT "//gbc:move cannot move p: it is a borrowed parameter of size (inferred, not owned); pin it owned with //gbc:param p=own on size to move it"
	return c.X + len(p.Name)
}

func label(s string) int {
	//gbc:move
	t := s // CANNOT "//gbc:move cannot move s: it is a borrowed parameter of label"
	return len(t)
}

func pass(p Point) string {
	//gbc:move
	return keep(p) // CANNOT "//gbc:move cannot move p: it is a borrowed parameter of pass"
}

// pinned owned, the move stands
//
//gbc:param p=own
func owned(p Point) int {
	//gbc:move
	c := p
	return c.X
}

func main() {
	p := Point{1, "z"}
	fmt.Println(size(p), label("ab"), pass(p))
	fmt.Println(owned(p))
}
