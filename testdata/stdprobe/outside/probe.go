// Package outside is a test library package lowered as "gbcoutside"
// (M67, internal/driver/internalpkg_test.go): outside crypto/, it may
// not import crypto/internal/boring.
package outside

import "gbc/stdlib/gosrc/crypto/internal/boring"

// Enabled is boring.Enabled.
func Enabled() bool { return boring.Enabled }
