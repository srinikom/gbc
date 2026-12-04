// Package counter implements store.Store without importing store: its
// analysis cannot see the interface, so Add keeps the mode counter infers
// (name ref), and main's conversion to store.Store is an error.
package counter

type Counter struct{ total int }

func (c *Counter) Add(name string, n int) { c.total += n + len(name) }
