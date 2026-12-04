// Package pair needs //gbc:shared on Counter (a hint can give it).
package pair

// Counter counts.
type Counter struct{ N int }

// Two returns two handles to one counter.
func Two() (*Counter, *Counter) {
	c := &Counter{}
	return c, c
}
