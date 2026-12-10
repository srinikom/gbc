package main

// color.ModelFunc stores a function value in a Model, which needs static
// function parameters (docs/design/0081-image.md decision 4 (a), M82
// T4); until then GBC's library marks it //gbc:unsupported, and a use of
// a library function so marked is a translate error (M82 T1).

import (
	"fmt"
	"image/color"
)

func gray4(c color.Color) color.Color { return color.GrayModel.Convert(c) }

func main() {
	m := color.ModelFunc(gray4) // CANNOT "call of color.ModelFunc, which is //gbc:unsupported: \"stores a function value in a Model; declare a type with a Convert method instead\""
	fmt.Println(m.Convert(color.White))
}
