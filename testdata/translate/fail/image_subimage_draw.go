package main

// Drawing into a sub-image (M82 T1, docs/design/0081-image.md decision 1
// (A)): a GBC sub-image is a copy of its parent's pixels, so writes
// through it would not reach the parent as Go's do. An assertion to an
// interface with a Set method, or a write through the asserted
// *image.T, is rejected with the advice to draw into the parent or to
// make an independent copy with //gbc:clone.

import (
	"image"
	"image/color"
)

type drawable interface {
	image.Image
	Set(x, y int, c color.Color)
}

func main() {
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	m.SubImage(image.Rect(1, 1, 3, 3)).(drawable).Set(1, 1, color.Black) // CANNOT "cannot draw into m.SubImage(image.Rect(1, 1, 3, 3)): a GBC sub-image is a copy of m's pixels, so writes would not reach m (draw into m with the rectangle image.Rect(1, 1, 3, 3) instead, or add //gbc:clone to keep an independent copy)"
	m.SubImage(image.Rect(1, 1, 3, 3)).(*image.RGBA).Set(1, 1, color.Black) // CANNOT "cannot draw into m.SubImage"
	sub := m.SubImage(image.Rect(2, 2, 4, 4))
	p := sub.(*image.RGBA) // CANNOT "cannot draw into m.SubImage(image.Rect(2, 2, 4, 4))"
	p.Pix[0] = 9
}
