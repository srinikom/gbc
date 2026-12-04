//go:build !gbc

package ring

import "reflect"

// Same reports whether two rings hold the same values in the same order.
func Same(a, b *Ring) bool {
	return reflect.DeepEqual(a.Snapshot(), b.Snapshot())
}
