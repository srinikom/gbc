package lib

// counter and state are unexported; New returns a counter as a Nexter,
// so no exported type holds them. counter holds mutex[state] by value:
// the instance and state must be defined in the same header
// (maintenance fix: the instance went to lib's public header and state
// to its private one, and the C build failed).
type state struct {
	n int
}

type counter struct {
	s mutex[state]
}

func (c ref[counter]) Next() int {
	g := c.s.Lock()
	g.n++
	v := g.n
	g.Unlock()
	return v
}

type Nexter interface {
	Next() int
}

func New() Nexter {
	return &counter{s: mutex(state{n: 0})}
}
