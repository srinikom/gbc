package lib

import "sync"

// counter and state are unexported; New returns a counter as a Nexter,
// so no exported type holds them. counter holds its guarded state by
// value in a mutex (//gbc:guards lowers it to mutex[counterMuGuarded]):
// the instance and the state must be defined in the same header
// (maintenance fix: the instance went to lib's public header and state
// to its private one, and the C build failed).
type state struct {
	n int
}

type counter struct {
	mu sync.Mutex //gbc:guards s
	s  state
}

func (c *counter) Next() int {
	c.mu.Lock()
	c.s.n++
	v := c.s.n
	c.mu.Unlock()
	return v
}

type Nexter interface {
	Next() int
}

func New() Nexter {
	return &counter{s: state{n: 0}}
}
