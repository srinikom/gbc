// Package png registers itself and reads the registry in its init.
package png

import (
	"fmt"

	"example.com/registry/reg"
)

func init() {
	reg.Register("png")
	fmt.Println("formats so far:", reg.Count())
}

// Loaded is called by main (GBC has no blank imports).
func Loaded() bool { return true }
