package main

// Go's subImager idiom (M82 T1, docs/design/0081-image.md decision 1
// (A)): GBC's image types' SubImage returns image.Image[_], a copy that
// borrows the image, so none implements an interface declaring
// SubImage(image.Rectangle) image.Image, and the assertion below would
// fail where Go's succeeds. The interface is rejected with the advice to
// assert to the concrete type.

import (
	"fmt"
	"image"
)

type subImager interface {
	SubImage(r image.Rectangle) image.Image // CANNOT "GBC's image types do not implement SubImage(image.Rectangle) image.Image"
}

func main() {
	var m image.Image = image.NewRGBA(image.Rect(0, 0, 8, 8))
	if s, ok := m.(subImager); ok {
		fmt.Println(s.SubImage(image.Rect(1, 1, 2, 2)).Bounds())
	}
}
