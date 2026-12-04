//go:build !gbc

package main

func (c *Counter) Add(s string) {
	c.n += len(s)
	c.names = append(c.names, s)
}

func (c *Counter) Total() int { return c.n }

func (c *Counter) Longest() string {
	best := ""
	for _, s := range c.names {
		if len(s) > len(best) {
			best = s
		}
	}
	return best
}

// wrap boxes xs as main.go's pack does: the translator's helper for it
// must not live only in this file, which gbc does not compile.
func wrap(xs []int) any { return xs }
