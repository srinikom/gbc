//go:build !gbc

package png

import "image/color"

// Go's spelling of model_gbc.go, which GBC compiles instead.

// modelIs reports whether m is the predefined model std.
func modelIs(m, std color.Model) bool {
	return m == std
}
