package main

// A registry in another package filled from this package's init
// (docs/design/0055-set-once-globals.md decision 4): rejected in reg.

import (
	"fmt"

	"example.com/registry/reg"
)

func init() {
	reg.Register("png")
	reg.Register("gif")
}

func main() {
	fmt.Println(reg.Count())
}
