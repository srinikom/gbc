//go:build gbc

package list

// Value and ValueMut are GBC syntax only (no Go twin: a Go *any result
// lowers to a mutable borrow).

// Value borrows e's value (Go's e.Value). It panics if e's slot was
// reused or e is an element of another list.
func (l ref[List]) Value(e Element) ref[any] {
	i := l.live(e)
	return &l.nodes[i].value
}

// ValueMut borrows e's value mutably (Go's e.Value written through).
func (l mut[List]) ValueMut(e Element) mut[any] {
	i := l.live(e)
	return mut(l.nodes[i].value)
}
