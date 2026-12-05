package main

// Named lifetimes in Go input (M55, docs/design/0049-per-field-lifetimes.md
// decision 7): each lifetime of a //gbc:borrows k v struct is checked
// on its own. The callee-side checks (a value of one lifetime stored or
// returned as the other) are in gbcsyntax/fail/per_field_lifetimes.go:
// the translator gives a method only the lifetime its fields' data has.

import "fmt"

//gbc:borrows k v
type Entry struct {
	key []byte //gbc:lifetime k
	val []byte //gbc:lifetime v
}

func NewEntry(key, val []byte) *Entry { return &Entry{key: key, val: val} }

func (e *Entry) Key() []byte { return e.key[:] }

func (e *Entry) Val() []byte { return e.val[:] }

// the value read keeps the value buffer borrowed, not the key's
func valueBufferWritten() {
	keys := []byte("k")
	vals := []byte("v")
	e := NewEntry(keys, vals)
	v := e.Val()
	keys[0] = 'x'
	vals[0] = 'w' // ERROR borrow "cannot assign to vals[_] because it is borrowed"
	fmt.Println(string(v))
}

// and the key read keeps the key buffer borrowed
func keyBufferWritten() {
	keys := []byte("k")
	vals := []byte("v")
	e := NewEntry(keys, vals)
	k := e.Key()
	vals[0] = 'w'
	keys[0] = 'x' // ERROR borrow "cannot assign to keys[_] because it is borrowed"
	fmt.Println(string(k))
}

// the entry itself keeps both
func entryStillUsed() {
	keys := []byte("k")
	vals := []byte("v")
	e := NewEntry(keys, vals)
	vals[0] = 'w' // ERROR borrow "cannot assign to vals[_] because it is borrowed"
	fmt.Println(string(e.Key()))
}

func main() {}
