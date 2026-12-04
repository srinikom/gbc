//go:build gbc

package words

import "testing"

type node struct {
	word string
	next rc[cell[node]]
}

func TestCycle(t mut[testing.T]) {
	a := rc(cell(node{word: "a"}))
	b := rc(cell(node{word: "b", next: clone(a)}))
	a.BorrowMut().next = clone(b)
	t.Log(clone(a.Borrow().next.Borrow().word), clone(b.Borrow().next.Borrow().word))
}
