// Package png registers itself (image/png's shape).
package png

import "example.com/registry/reg"

func init() {
	reg.RegisterFormat("png", "\x89PNG")
	reg.RegisterHash(reg.SHA256, 32)
	reg.Register("pngdb", "png driver")
}

// Loaded is called by main: GBC does not support blank imports yet.
func Loaded() bool { return true }
