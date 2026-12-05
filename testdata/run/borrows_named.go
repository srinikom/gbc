// gocompat
package main

// Named lifetimes (M55, docs/design/0049-per-field-lifetimes.md
// decision 7): //gbc:borrows k v gives Entry two lifetimes, so a key
// read from an entry borrows only the key's buffer: the value buffers
// can be written while the key is used.

import "fmt"

//gbc:borrows k v
type Entry struct {
	key []byte //gbc:lifetime k
	val []byte //gbc:lifetime v
	n   int
}

func NewEntry(key, val []byte) *Entry {
	return &Entry{key: key, val: val, n: len(val)}
}

func (e *Entry) Key() []byte { return e.key[:] }

func (e *Entry) Val() []byte { return e.val }

func (e *Entry) SetVal(v []byte) {
	e.val = v
	e.n = len(v)
}

func main() {
	keys := []byte("user")
	first := []byte("first")
	second := []byte("second")
	e := NewEntry(keys[:2], first)
	k := e.Key()
	e.SetVal(second)
	fmt.Println(string(e.Key()), string(e.Val()), e.n)
	// e is no longer used: its value buffers may be written while k,
	// which borrows only keys, is still used
	first[0] = 'F'
	second[0] = 'S'
	fmt.Println(string(k), string(first), string(second))
}
