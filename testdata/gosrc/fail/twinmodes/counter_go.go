//go:build !gbc

package main

func (c *Counter) Add(s string) { // CANNOT "the gbc twin counter_gbc.go:9 declares (c mut[Counter]) Add(s string), but this function lowers to (c mut[Counter]) Add(s ref[string])"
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
