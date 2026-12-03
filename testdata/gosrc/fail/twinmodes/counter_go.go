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
