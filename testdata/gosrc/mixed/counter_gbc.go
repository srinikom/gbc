//go:build gbc

package main

// The same methods with explicit modes: the receiver is borrowed mutably
// or shared, the string argument is borrowed, and Longest returns a copy
// of the longest name (longest borrows the names as a view[string]).

func (c mut[Counter]) Add(s ref[string]) {
	c.n += len(s)
	c.names = append(c.names, clone(*s))
}

func (c ref[Counter]) Total() int { return c.n }

func (c ref[Counter]) Longest() string {
	return clone(*longest(c.names[:]))
}

func longest(xs view[string]) ref[string] {
	b := 0
	for i := range xs {
		if len(xs[i]) > len(xs[b]) {
			b = i
		}
	}
	return &xs[b]
}
