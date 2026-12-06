// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package list implements a doubly linked list.
//
// To iterate over a list (where l is a *List):
//
//	for e := l.Front(); e != nil; e = e.Next() {
//		// do something with e.Value
//	}
//
// GBC standard library (M74, docs/design/0067-linked-containers.md):
// not Go's source. Go's elements point at their neighbours and at their
// list, which single ownership forbids; here the List owns its nodes in
// an arena (a slice whose slot 0 is Go's sentinel root) and an Element
// is a handle: the identity of the list that made it, its slot and the
// slot's generation, plain data copied freely (the zero Element is Go's
// nil *Element). A handle reaches nothing by itself, so the element
// operations Go declares on *Element are methods of the List taking the
// handle: l.Next(e), l.Prev(e), l.Value(e) (a borrow of the list),
// l.ValueMut(e), l.SetValue(e, v); Go programs keep writing e.Next(),
// e.Value, and the translator finds the list (0067 decision 3).
//
// Every handle is checked (identity, bounds, generation) before its
// slot is read. A removed element's slot keeps its value (Go's removed
// Element keeps its Value) until the slot is reused; freed slots are
// reused oldest first, and a slot whose generation is exhausted is
// retired. Where Go's result does not need the element's old value
// (Next/Prev of a removed element: nil; moves and removals of an
// element not in the list: no-ops) GBC gives Go's result; reading the
// value of an element whose slot was reused, or of an element of
// another list, panics (Go would still have the value).
//
// Other differences: Remove moves the value out (Detach removes and
// keeps it); Init returns nothing and gives the list a new identity, so
// elements of the list before Init become foreign (Go leaves them
// linked into the reset list); PushBackList and PushFrontList copy only
// boolean, numeric and string values (an any cannot be cloned in
// general).
package list

import "sync/atomic"

// ids hands out list identities; 0 is no list (the nil Element, the
// zero List before its first insertion).
var ids atomic.Uint64

// Element is an element of a linked list: a handle naming a slot of
// the list that made it. The zero Element is Go's nil *Element.
type Element struct {
	list uint64 // the identity of the list that made it (0: nil)
	idx  int32  // its slot
	gen  uint32 // the slot's generation when it was made
}

// IsNil reports whether e is the nil element (Go's e == nil).
func (e Element) IsNil() bool { return e.list == 0 }

// Equal reports whether e and f are the same element (Go's e == f).
func (e Element) Equal(f Element) bool {
	return e.list == f.list && e.idx == f.idx && e.gen == f.gen
}

const (
	linked   = 1 // in the list
	detached = 2 // removed: the value stays until the slot is reused
	maxGen   = ^uint32(0)
)

type node struct {
	value      any
	next, prev int32 // slots; 0 is the sentinel root
	gen        uint32
	state      uint8
	nextFree   int32 // the next freed slot (0: none)
}

// List represents a doubly linked list.
// The zero value for List is an empty list ready to use.
type List struct {
	id       uint64 // 0 until the first insertion after New, Init or the zero value
	nodes    []node // nodes[0] is the sentinel root
	freeHead int32  // freed slots, oldest first (0: none)
	freeTail int32
	len      int // current list length excluding the sentinel
}

// Init initializes or clears list l. Unlike Go's, it returns nothing;
// the list gets a new identity, so elements of the list before Init
// are elements of another list.
//
//gbc:recv mut
func (l *List) Init() {
	l.nodes = nil
	l.id = 0
	l.freeHead = 0
	l.freeTail = 0
	l.len = 0
}

// New returns an initialized list.
func New() *List { return &List{} }

// Len returns the number of elements of list l.
// The complexity is O(1).
func (l *List) Len() int { return l.len }

// handle returns the handle of slot i.
func (l *List) handle(i int32) Element {
	if i == 0 {
		return Element{}
	}
	return Element{list: l.id, idx: i, gen: l.nodes[i].gen}
}

// Front returns the first element of list l or nil if the list is empty.
func (l *List) Front() Element {
	if l.len == 0 {
		return Element{}
	}
	return l.handle(l.nodes[0].next)
}

// Back returns the last element of list l or nil if the list is empty.
func (l *List) Back() Element {
	if l.len == 0 {
		return Element{}
	}
	return l.handle(l.nodes[0].prev)
}

// nilElement panics as Go does when a method dereferences a nil
// *Element.
func nilElement() {
	panic("runtime error: invalid memory address or nil pointer dereference")
}

// slot returns e's slot if e is an element of l that is in the list or
// was removed from it and whose slot was not reused since, or -1.
func (l *List) slot(e Element) int32 {
	if e.list == 0 {
		nilElement()
	}
	if e.list != l.id || e.idx <= 0 || int(e.idx) >= len(l.nodes) || l.nodes[e.idx].gen != e.gen {
		return -1
	}
	return e.idx
}

// in returns e's slot if e is in the list (Go's e.list == l), or -1.
func (l *List) in(e Element) int32 {
	i := l.slot(e)
	if i < 0 || l.nodes[i].state != linked {
		return -1
	}
	return i
}

// live returns e's slot, or panics: its value is needed and GBC no
// longer has it (Go still would).
func (l *List) live(e Element) int32 {
	i := l.slot(e)
	if i < 0 {
		if e.list != l.id {
			panic("list: element of another list")
		}
		panic("list: element used after its slot was reused")
	}
	return i
}

// Next returns the next list element or nil (Go's e.Next()).
func (l *List) Next(e Element) Element {
	i := l.in(e)
	if i < 0 {
		return Element{}
	}
	return l.handle(l.nodes[i].next)
}

// Prev returns the previous list element or nil (Go's e.Prev()).
func (l *List) Prev(e Element) Element {
	i := l.in(e)
	if i < 0 {
		return Element{}
	}
	return l.handle(l.nodes[i].prev)
}

// SetValue replaces e's value (Go's e.Value = v).
//
//gbc:param v=own
func (l *List) SetValue(e Element, v any) {
	i := l.live(e)
	l.nodes[i].value = v
}

// lazyInit lazily initializes a zero List value.
func (l *List) lazyInit() {
	if l.id == 0 {
		l.id = ids.Add(1)
		l.nodes = append(l.nodes, node{})
	}
}

// alloc returns a slot holding v: the oldest freed slot, or a new one.
//
//gbc:param v=own
func (l *List) alloc(v any) int32 {
	if l.freeHead != 0 {
		i := l.freeHead
		l.freeHead = l.nodes[i].nextFree
		if l.freeHead == 0 {
			l.freeTail = 0
		}
		n := &l.nodes[i]
		n.gen++
		n.value = v
		n.nextFree = 0
		return i
	}
	l.nodes = append(l.nodes, node{value: v, gen: 1})
	return int32(len(l.nodes) - 1)
}

// insertValue inserts v after slot at, increments l.len, and returns
// the new element.
//
//gbc:param v=own
func (l *List) insertValue(v any, at int32) Element {
	i := l.alloc(v)
	next := l.nodes[at].next
	l.nodes[i].prev = at
	l.nodes[i].next = next
	l.nodes[i].state = linked
	l.nodes[at].next = i
	l.nodes[next].prev = i
	l.len++
	return l.handle(i)
}

// remove removes slot i from its list, decrements l.len, and frees the
// slot (its value stays until the slot is reused).
func (l *List) remove(i int32) {
	prev, next := l.nodes[i].prev, l.nodes[i].next
	l.nodes[prev].next = next
	l.nodes[next].prev = prev
	l.nodes[i].next = 0
	l.nodes[i].prev = 0
	l.nodes[i].state = detached
	l.len--
	if l.nodes[i].gen == maxGen {
		return // retired: a newer handle could not be told apart
	}
	if l.freeTail != 0 {
		l.nodes[l.freeTail].nextFree = i
	} else {
		l.freeHead = i
	}
	l.freeTail = i
}

// move moves slot i to next to at.
func (l *List) move(i, at int32) {
	if i == at {
		return
	}
	prev, next := l.nodes[i].prev, l.nodes[i].next
	l.nodes[prev].next = next
	l.nodes[next].prev = prev

	next = l.nodes[at].next
	l.nodes[i].prev = at
	l.nodes[i].next = next
	l.nodes[at].next = i
	l.nodes[next].prev = i
}

// Remove removes e from l if e is an element of list l, and moves its
// value out. It panics if e's slot was reused or e is an element of
// another list (Go returns e.Value there).
func (l *List) Remove(e Element) any {
	i := l.live(e)
	if l.nodes[i].state == linked {
		l.remove(i)
	}
	//gbc:take
	v := l.nodes[i].value
	return v
}

// Detach removes e from l if e is an element of list l (Go's Remove
// with its result unused); the element's value stays readable through
// e until its slot is reused.
func (l *List) Detach(e Element) {
	i := l.in(e)
	if i >= 0 {
		l.remove(i)
	}
}

// PushFront inserts a new element e with value v at the front of list l and returns e.
//
//gbc:param v=own
func (l *List) PushFront(v any) Element {
	l.lazyInit()
	return l.insertValue(v, 0)
}

// PushBack inserts a new element e with value v at the back of list l and returns e.
//
//gbc:param v=own
func (l *List) PushBack(v any) Element {
	l.lazyInit()
	at := l.nodes[0].prev
	return l.insertValue(v, at)
}

// InsertBefore inserts a new element e with value v immediately before mark and returns e.
// If mark is not an element of l, the list is not modified.
//
//gbc:param v=own
func (l *List) InsertBefore(v any, mark Element) Element {
	m := l.in(mark)
	if m < 0 {
		return Element{}
	}
	at := l.nodes[m].prev
	return l.insertValue(v, at)
}

// InsertAfter inserts a new element e with value v immediately after mark and returns e.
// If mark is not an element of l, the list is not modified.
//
//gbc:param v=own
func (l *List) InsertAfter(v any, mark Element) Element {
	m := l.in(mark)
	if m < 0 {
		return Element{}
	}
	return l.insertValue(v, m)
}

// MoveToFront moves element e to the front of list l.
// If e is not an element of l, the list is not modified.
func (l *List) MoveToFront(e Element) {
	i := l.in(e)
	if i < 0 || l.nodes[0].next == i {
		return
	}
	l.move(i, 0)
}

// MoveToBack moves element e to the back of list l.
// If e is not an element of l, the list is not modified.
func (l *List) MoveToBack(e Element) {
	i := l.in(e)
	if i < 0 || l.nodes[0].prev == i {
		return
	}
	at := l.nodes[0].prev
	l.move(i, at)
}

// MoveBefore moves element e to its new position before mark.
// If e or mark is not an element of l, or e == mark, the list is not modified.
func (l *List) MoveBefore(e, mark Element) {
	i := l.in(e)
	if i < 0 {
		return
	}
	m := l.in(mark)
	if m < 0 || i == m {
		return
	}
	at := l.nodes[m].prev
	l.move(i, at)
}

// MoveAfter moves element e to its new position after mark.
// If e or mark is not an element of l, or e == mark, the list is not modified.
func (l *List) MoveAfter(e, mark Element) {
	i := l.in(e)
	if i < 0 {
		return
	}
	m := l.in(mark)
	if m < 0 || i == m {
		return
	}
	l.move(i, m)
}

// PushBackList inserts a copy of another list at the back of list l.
// The lists l and other may not be the same (GBC: a borrow error). Only
// boolean, numeric and string values are copied; another value panics.
func (l *List) PushBackList(other *List) {
	l.lazyInit()
	for i, e := other.len, other.nodes0Next(); i > 0; i, e = i-1, other.nodes[e].next {
		at := l.nodes[0].prev
		l.insertValue(copyValue(other.nodes[e].value), at)
	}
}

// PushFrontList inserts a copy of another list at the front of list l.
// The lists l and other may not be the same (GBC: a borrow error). Only
// boolean, numeric and string values are copied; another value panics.
func (l *List) PushFrontList(other *List) {
	l.lazyInit()
	for i, e := other.len, other.nodes0Prev(); i > 0; i, e = i-1, other.nodes[e].prev {
		l.insertValue(copyValue(other.nodes[e].value), 0)
	}
}

func (l *List) nodes0Next() int32 {
	if l.len == 0 {
		return 0
	}
	return l.nodes[0].next
}

func (l *List) nodes0Prev() int32 {
	if l.len == 0 {
		return 0
	}
	return l.nodes[0].prev
}
