// Package counter implements store.Store with a mutating Add.
package counter

type Counter struct {
	counts map[string]int
	total  int
}

func New() *Counter { return &Counter{counts: map[string]int{}} }

func (c *Counter) Add(name string, n int) {
	c.counts[name] += n
	c.total += n
}

func (c *Counter) Total() int { return c.total }

func (c *Counter) Count(name string) int { return c.counts[name] }
