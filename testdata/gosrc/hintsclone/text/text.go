// Package text is a dependency whose Node keeps sub-slices of its input
// (blackfriday's shape, B1/B3): Node needs //gbc:clone on Literal, given
// by testdata/gosrc/hintsclone/app's gbc.hints (M97 T2,
// TestHintsCloneField).
package text

// Node is a leaf of a parsed text.
type Node struct {
	Literal []byte
}

// Words splits data at spaces into nodes holding sub-slices of data.
func Words(data []byte) []*Node {
	var out []*Node
	beg := 0
	for i := 0; i <= len(data); i++ {
		if i == len(data) || data[i] == ' ' {
			n := &Node{}
			n.Literal = data[beg:i]
			out = append(out, n)
			beg = i + 1
		}
	}
	return out
}
