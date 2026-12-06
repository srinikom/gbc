//go:build gbc

package bytes

// Clone returns a copy of b[:len(b)]: nil for a nil b, an empty non-nil
// slice for an empty one (docs/design/0054-empty-slices.md; GBC's
// clone of a view keeps the two apart, and a view cannot be compared
// with nil).
func Clone(b view[byte]) []byte { return clone(b) }
