//go:build gbc

package png

import "image/color"

// modelIs reports whether m is the predefined model std (GBC: Go's
// m == std; GBC compares interface values only with nil).
func modelIs(m ref[color.Model], std ref[color.Model]) bool {
	return color.SameModel(m, std)
}
