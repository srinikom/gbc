//go:build gbc

package ring

// Value, ValueMut and Do are GBC syntax only (no Go twin: a Go *any
// result lowers to a mutable borrow, and Do's callback borrows each
// value).

// zero is the value of the zero Ring's element before it is set.
var zero any

// Value borrows the value of the cursor's element (Go's r.Value).
func (r ref[Ring]) Value() ref[any] {
	if r.isNil {
		nilRing()
	}
	if r.nodes == nil {
		return &zero
	}
	return &r.nodes[r.cur].value
}

// ValueMut borrows the value of the cursor's element mutably (Go's
// r.Value written through).
func (r mut[Ring]) ValueMut() mut[any] {
	r.init()
	return mut(r.nodes[r.cur].value)
}

// Do calls function f on each element of the ring, in forward order,
// starting at the cursor; f borrows each value. The behavior of Do is
// undefined if f changes *r (GBC: f cannot reach r).
func (r ref[Ring]) Do(f func(ref[any])) {
	if r.isNil {
		return
	}
	if r.nodes == nil {
		f(&zero)
		return
	}
	f(&r.nodes[r.cur].value)
	for p := r.nodes[r.cur].next; p != r.cur; p = r.nodes[p].next {
		f(&r.nodes[p].value)
	}
}
