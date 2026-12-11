//go:build gbc

package main

// Handle identity on rc and arc (docs/design/0073-borrowing-struct-
// shapes.md decision 5): == and != compare whether two handles of one
// type point at the same object; neither operand is consumed and no
// count changes, so both handles stay usable after the comparison. A
// weak handle compares after its upgrade (nil once the object is gone).

import "fmt"

type Doc struct{ words int }

func same(a, b rc[Doc]) bool { return a == b }

func up(w ref[weak[Doc]]) rc[Doc] {
	p, _ := w.Upgrade()
	return p
}

func main() {
	r := rc(Doc{1})
	s := clone(r)
	t := rc(Doc{1})
	fmt.Println(r == s, r != s, r == t, r != t, same(clone(r), clone(s)))
	fmt.Println(r.words, s.words, t.words)

	a := arc(mutex(Doc{2}))
	b := clone(a)
	c := arc(mutex(Doc{2}))
	fmt.Println(a == b, a == c, b != c)

	w := weak(r)
	fmt.Println(up(&w) == r, up(&w) == t)
	{
		u := rc(Doc{3})
		w = weak(u)
		fmt.Println(up(&w) == u)
	}
	fmt.Println(up(&w) != r, up(&w) != t) // nil once u is gone: still neither
}

// Equivalent Go program (go run prints the same; in Go w keeps u alive):
//
//	type Doc struct{ words int }
//	func same(a, b *Doc) bool { return a == b }
//	func main() {
//		r := &Doc{1}; s := r; t := &Doc{1}
//		fmt.Println(r == s, r != s, r == t, r != t, same(r, s))
//		fmt.Println(r.words, s.words, t.words)
//		a := &Doc{2}; b := a; c := &Doc{2}
//		fmt.Println(a == b, a == c, b != c)
//		w := r
//		fmt.Println(w == r, w == t)
//		{ u := &Doc{3}; w = u; fmt.Println(w == u) }
//		fmt.Println(w != r, w != t)
//	}
