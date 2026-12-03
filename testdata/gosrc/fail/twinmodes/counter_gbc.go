//go:build gbc

package main

// Add takes its string by value, but the translator infers a borrow from
// the !gbc twin (which only reads s) and lowers main's calls to Add(&"..."):
// the twins' modes must agree (0040 implementation notes, T5).

func (c mut[Counter]) Add(s string) {
	c.n += len(s)
	c.names = append(c.names, s)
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
