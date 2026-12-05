// Named lifetimes in //gbc:borrows (M55, M53 proposal P4;
// docs/design/0049-per-field-lifetimes.md decision 7): a Pair borrows
// its key from a long-lived buffer and its value from a short-lived
// one. With one lifetime a key read from the pair would keep the value
// buffer borrowed too; //gbc:borrows k v and //gbc:lifetime on each
// field give the struct two, so the value buffer can be replaced while
// the key is in use
// (TestBorrowsNamed checks the lowering and runs it against go run).
package main

import "fmt"

//gbc:borrows k v
type Pair struct {
	key []byte //gbc:lifetime k
	val []byte //gbc:lifetime v
	n   int
}

func NewPair(key, val []byte) *Pair {
	return &Pair{key: key, val: val, n: len(val)}
}

// Key's result has the key's lifetime, not the value's.
func (p *Pair) Key() []byte { return p.key[:] }

func (p *Pair) Val() []byte { return p.val }

func main() {
	keys := []byte("name")
	vals := []byte("gbc")
	p := NewPair(keys, vals)
	fmt.Println(string(p.Key()), string(p.Val()), p.n)
	k := p.Key()
	vals = []byte("replaced") // the pair's value buffer goes; the key stays
	fmt.Println(string(k), string(vals))
}
