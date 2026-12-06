// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ring implements operations on circular lists.
//
// GBC standard library (M74, docs/design/0067-linked-containers.md
// decision 9): not Go's source. A Go *Ring is both an element and the
// whole ring, and Go programs move pointers around a ring that nothing
// else owns. Here a Ring value owns the ring's elements (an arena whose
// slots link circularly) and holds a cursor, the element Go's pointer
// names. Next, Prev and Move consume the ring and return it with the
// cursor moved (r = r.Next()), so there is never a second name for one
// ring; Link consumes both rings (two distinct rings: a second pointer
// into one ring cannot exist); Unlink moves the removed elements into a
// new ring it returns. The element's value is r.Value() (a borrow),
// r.ValueMut() and r.SetValue(v) (Go's r.Value field).
//
// The zero Ring is Go's zero Ring, a one-element ring with a nil
// value; New(n) with n <= 0 returns the nil ring (Go's nil *Ring),
// which IsNil reports. Unlink of a multiple of the ring's length
// removes nothing and returns the nil ring (Go returns r.Next(), a
// pointer into r).
package ring

// A Ring is an element of a circular list, or ring: the ring's elements
// and a cursor naming one of them.
type Ring struct {
	nodes []node // nil: the zero Ring (one element) or the nil ring
	cur   int32
	isNil bool // the nil ring: New(n) with n <= 0
}

type node struct {
	value      any
	next, prev int32
}

// nilRing panics as Go does when a method dereferences a nil *Ring.
func nilRing() {
	panic("runtime error: invalid memory address or nil pointer dereference")
}

// IsNil reports whether r is the nil ring (Go's r == nil).
func (r *Ring) IsNil() bool { return r.isNil }

// init makes the zero Ring's one element.
func (r *Ring) init() {
	if r.isNil {
		nilRing()
	}
	if r.nodes == nil {
		r.nodes = append(r.nodes, node{})
	}
}

// Next returns the ring with its cursor at the next element. r must
// not be empty.
//
//gbc:recv own
func (r Ring) Next() Ring {
	r.init()
	r.cur = r.nodes[r.cur].next
	return r
}

// Prev returns the ring with its cursor at the previous element. r
// must not be empty.
//
//gbc:recv own
func (r Ring) Prev() Ring {
	r.init()
	r.cur = r.nodes[r.cur].prev
	return r
}

// Move moves the cursor n % r.Len() elements backward (n < 0) or
// forward (n >= 0) in the ring and returns the ring. r must not be
// empty.
//
//gbc:recv own
func (r Ring) Move(n int) Ring {
	r.init()
	switch {
	case n < 0:
		for ; n < 0; n++ {
			r.cur = r.nodes[r.cur].prev
		}
	case n > 0:
		for ; n > 0; n-- {
			r.cur = r.nodes[r.cur].next
		}
	}
	return r
}

// New creates a ring of n elements.
func New(n int) Ring {
	if n <= 0 {
		return Ring{isNil: true}
	}
	r := Ring{nodes: make([]node, n)}
	for i := 0; i < n; i++ {
		r.nodes[i].next = int32((i + 1) % n)
		r.nodes[i].prev = int32((i + n - 1) % n)
	}
	return r
}

// SetValue sets the value of the cursor's element (Go's r.Value = v).
//
//gbc:param v=own
func (r *Ring) SetValue(v any) {
	r.init()
	r.nodes[r.cur].value = v
}

// Link connects ring r with ring s such that r.Next() becomes s and
// returns the joined ring with its cursor at the original value of
// r.Next(). r must not be empty. The rings must be distinct (in GBC,
// two rings are always distinct): Link consumes both, and the result
// holds the elements of both.
//
//gbc:recv own
//gbc:param s=own
func (r Ring) Link(s Ring) Ring {
	r.init()
	n := r.nodes[r.cur].next
	if s.isNil {
		r.cur = n
		return r
	}
	s.init()
	off := int32(len(r.nodes))
	sp := s.nodes[s.cur].prev + off
	sc := s.cur + off
	for i := range s.nodes {
		//gbc:take
		v := s.nodes[i].value
		r.nodes = append(r.nodes, node{value: v, next: s.nodes[i].next + off, prev: s.nodes[i].prev + off})
	}
	// r -> s ... p -> n
	r.nodes[r.cur].next = sc
	r.nodes[sc].prev = r.cur
	r.nodes[n].prev = sp
	r.nodes[sp].next = n
	r.cur = n
	return r
}

// Unlink removes n % r.Len() elements from the ring r, starting at
// r.Next(), and returns them as a ring with its cursor at the first.
// If n % r.Len() == 0, r remains unchanged and the result is the nil
// ring (Go returns r.Next(), a pointer into r). r must not be empty.
func (r *Ring) Unlink(n int) Ring {
	if n <= 0 {
		return Ring{isNil: true}
	}
	r.init()
	l := len(r.nodes)
	k := (n + 1) % l // the element after the removed ones is r.Move(n+1)
	removed := (k + l - 1) % l
	if removed == 0 {
		return Ring{isNil: true}
	}
	out := Ring{nodes: make([]node, removed)}
	p := r.nodes[r.cur].next
	for i := 0; i < removed; i++ {
		//gbc:take
		v := r.nodes[p].value
		out.nodes[i].value = v
		out.nodes[i].next = int32((i + 1) % removed)
		out.nodes[i].prev = int32((i + removed - 1) % removed)
		p = r.nodes[p].next
	}
	r.nodes[r.cur].next = p
	r.nodes[p].prev = r.cur
	r.compact()
	return out
}

// compact rebuilds the arena with the ring's elements only, the cursor
// at slot 0.
func (r *Ring) compact() {
	var order []int32
	p := r.cur
	for {
		order = append(order, p)
		p = r.nodes[p].next
		if p == r.cur {
			break
		}
	}
	n := len(order)
	nodes := make([]node, n)
	for i, q := range order {
		//gbc:take
		v := r.nodes[q].value
		nodes[i].value = v
		nodes[i].next = int32((i + 1) % n)
		nodes[i].prev = int32((i + n - 1) % n)
	}
	r.nodes = nodes
	r.cur = 0
}

// Len computes the number of elements in ring r.
// It executes in time proportional to the number of elements.
func (r *Ring) Len() int {
	if r.isNil {
		return 0
	}
	if r.nodes == nil {
		return 1
	}
	n := 1
	for p := r.nodes[r.cur].next; p != r.cur; p = r.nodes[p].next {
		n++
	}
	return n
}
