package main

// A GBC sub-image borrows its parent (image.Image[_], M82 T1,
// docs/design/0081-image.md decision 1 (A)): it cannot be stored where
// a lifetime-free image.Image is needed. //gbc:clone on the statement
// stores an independent copy instead (testdata/run/image_subimage.go).

import (
	"fmt"
	"image"
)

type cache struct{ m image.Image }

func main() {
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var c cache
	c.m = m.SubImage(image.Rect(0, 0, 2, 2)) // ERROR lifetime "cannot convert m.SubImage(...) (type image.Image[_]) to image.Image in assignment: its value borrows"
	fmt.Println(c.m.Bounds())
}
