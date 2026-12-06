package main

// A registry read during package initialization (png's init) and
// written after main starts (docs/design/0059-package-init-order.md
// rules R and W): both rejected. (testdata/pkgs/run/registry is the
// accepted form.)

import (
	"fmt"

	"example.com/registry/png"
	"example.com/registry/reg"
)

func init() {
	reg.Register("gif")
}

func main() {
	reg.Register("bmp") // ERROR mutability "registration function reg.Register writes registry formats, but it may run after main starts: main calls reg.Register"
	fmt.Println(png.Loaded(), reg.Names())
}
