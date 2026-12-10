package main

// A GBC sub-image is a copy of the pixels Go's would share, typed
// image.Image[_]: it keeps its parent shared-borrowed while it lives
// (M82 T1, docs/design/0081-image.md decision 1 (A)), so writing the
// parent before the sub-image's last use is the checker's borrow error
// (in Go the sub-image would see the write; the copy would not).
// testdata/run/image_subimage.go has the accepted order.

import (
	"fmt"
	"image"
	"image/color"
)

func main() {
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	sub := m.SubImage(image.Rect(1, 1, 3, 3))
	m.Set(1, 1, color.White) // ERROR borrow "cannot borrow *m as mutable because it is also borrowed as shared"
	fmt.Println(sub.At(1, 1))

	s := m.SubImage(image.Rect(2, 2, 4, 4)).(*image.RGBA)
	m.Pix[0] = 1 // ERROR borrow "cannot assign to m.Pix[_] because it is borrowed"
	fmt.Println(s.Pix[0])
}
