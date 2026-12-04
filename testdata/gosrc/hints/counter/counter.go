// Package counter is a dependency that needs //gbc:shared on Counter:
// Pair returns two pointers to one value. Its module cannot be edited,
// so testdata/gosrc/hints/app provides the directive in gbc.hints
// (M50 T6).
package counter

// Counter counts.
type Counter struct{ N int }

// Inc adds one.
func (c *Counter) Inc() { c.N++ }

// Pair returns two handles to one counter.
func Pair() (*Counter, *Counter) {
	c := &Counter{}
	return c, c
}
