//go:build gbc

package lib

// Equal without reflect (unsupported in GBC).
func Equal(a view[int], b view[int]) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
