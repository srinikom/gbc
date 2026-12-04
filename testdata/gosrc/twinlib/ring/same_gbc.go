//go:build gbc

package ring

// Same without reflect (unsupported in GBC): compare the snapshots
// element by element.
func Same(a ref[Ring], b ref[Ring]) bool {
	x := a.Snapshot()
	y := b.Snapshot()
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}
