package main

// Drawing an image onto itself (M82 T2, docs/design/0081-image.md
// decision 2): draw.Draw lends dst mutably and src shared, so the same
// image as both is the checker's borrow error; the translator's advice
// suggests drawing from a copy (Go's overlap handling gives the result
// of drawing from a copy): a //gbc:clone sub-image of the whole image.

import (
	"image"
	"image/draw"
)

func main() {
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(m, image.Rect(0, 1, 8, 8), m, image.Pt(0, 0), draw.Src) // ERROR borrow "cannot borrow *m as shared because it is also borrowed as mutable" // ERROR borrow "draw from a copy (//gbc:clone above src := m.SubImage(m.Bounds()), then pass src)"
}
