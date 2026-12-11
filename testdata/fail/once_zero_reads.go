package main

// Reads before Do (docs/design/0072-translator-corpus-gaps-4.md
// decision 1c): a field a Once's Do sets may be read where no Do
// dominates the read only if no composite literal sets it (it is its
// zero value until Do finishes) and the read is used in its statement.
// Rejected: such a read of a field the literal set, a borrow of the
// field kept past the statement (bound, returned other than as an
// interface result, decision 1e, addressed or a deferred call's
// argument), one held across a later Do, and a read in
// a function the Do function calls (Go reads what Do wrote so far
// there, GBC would read zero).

import (
	"fmt"
	"sync"
)

type Res struct{ name string }

type Cache struct {
	name  string
	once  sync.Once
	items []string
	res   *Res
	count int
	err   error
}

func NewCache(name string) *Cache { return &Cache{name: name} }

func (c *Cache) load() {
	c.name = c.name + "!"
	c.items = append(c.items, "a", "b")
	c.res = &Res{name: c.name}
	c.count = size(c)
	c.err = fmt.Errorf("loaded %d", c.count)
}

// a function, not a method of c: not passed the group (M94 T24 passes
// it to methods on the receiver)
func size(c *Cache) int {
	return len(c.items) // ERROR translate "c.items is set once by c.once.Do and read in size, which the function passed to Do calls"
}

func (c *Cache) Name() string {
	return c.name // ERROR translate "c.name is set once by c.once.Do: read it only after c.once.Do(...) (or a method that starts with it) on the same variable"
}

func (c *Cache) Items() []string {
	return c.items // ERROR translate "c.items is set once by c.once.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
}

// errgroup's Wait: accepted since decision 1e, a result borrowing c
// (fail/once_result_reads.go has the rejected forms)
func (c *Cache) Err() error {
	return c.err
}

func (c *Cache) Peeked() int {
	items := c.items // ERROR translate "c.items is set once by c.once.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
	p := &c.count    // ERROR translate "c.count is set once by c.once.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
	return len(items) + *p
}

func (c *Cache) Later() {
	defer fmt.Println(c.items) // ERROR translate "c.items is set once by c.once.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
}

func (c *Cache) Early() string {
	res := c.res // ERROR translate "c.res is used before c.once.Do, which sets it, and held across it: read it after the Do"
	c.once.Do(c.load)
	return res.name
}

// accepted: a value read before Do, used in its statement
func (c *Cache) Ready() bool {
	return c.count > 0 && len(c.items) == 2 && c.res != nil && c.err != nil && len(c.err.Error()) > 0
}

func main() {
	c := NewCache("x")
	fmt.Println(c.Ready(), c.Name(), c.Items(), c.Peeked(), c.Early(), c.Ready(), c.Err())
	c.Later()
}
