//go:build gbc

package lib

type base struct {
	Open  int
	inner int
}

func (b ref[base]) Shown() int  { return b.Open }
func (b ref[base]) hidden() int { return b.inner }

// Wrapped embeds an unexported type: only its exported members are
// promoted to other packages.
type Wrapped struct {
	base
	W int
}
