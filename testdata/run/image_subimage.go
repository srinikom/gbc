// gocompat

package main

// Sub-images (M82 T1, docs/design/0081-image.md decision 1 (A)): GBC's
// SubImage returns an owned copy of the pixels Go's would share, typed
// image.Image[_], so the parent stays shared-borrowed while the
// sub-image lives and no accepted program can tell the copy from Go's
// alias. The translator ends a local sub-image after its last use, so
// the parent is drawn to afterwards as in Go; //gbc:clone gives an
// independent copy that may be stored in a slice and written. Every
// read here equals Go's (the clones are written only where Go's writes
// would reach pixels nothing reads afterwards).

import (
	"fmt"
	"image"
	"image/color"
)

func fill(m *image.RGBA) {
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			m.Set(x, y, color.RGBA{uint8(x * 16), uint8(y * 16), 7, 255})
		}
	}
}

// sum reads a sub-image through the image.Image interface.
func sum(m image.Image) uint32 {
	var t uint32
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, b, _ := m.At(x, y).RGBA()
			t += r>>8 + g>>8 + b>>8
		}
	}
	return t
}

func main() {
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	fill(m)

	// read through the sub-image, then draw into the parent
	sub := m.SubImage(image.Rect(2, 2, 5, 6))
	s := sub.(*image.RGBA)
	fmt.Println(sub.Bounds(), sub.At(3, 3), len(s.Pix), s.Stride, s.PixOffset(3, 3), s.Pix[:4])
	fmt.Println("sum", sum(sub))
	m.Set(3, 3, color.White) // after the sub-image's last use
	fmt.Println(m.At(3, 3))

	// a sub-image made after the parent changed sees the change
	again := m.SubImage(image.Rect(3, 3, 4, 4))
	fmt.Println(again.At(3, 3), sum(again))

	// independent copies: stored in a slice, each written
	var thumbs []image.Image
	for i := 0; i < 3; i++ {
		//gbc:clone
		t := m.SubImage(image.Rect(3*i, 5, 3*i+2, 7))
		t.(*image.RGBA).Set(3*i, 5, color.Black)
		thumbs = append(thumbs, t)
	}
	for _, t := range thumbs {
		b := t.Bounds()
		fmt.Println(b, t.At(b.Min.X, b.Min.Y), t.At(b.Max.X-1, b.Max.Y-1))
	}
	fmt.Println(m.At(7, 7), m.At(4, 5))

	// other image types
	g := image.NewGray(image.Rect(0, 0, 4, 4))
	g.Set(2, 2, color.Gray{200})
	gs := g.SubImage(image.Rect(1, 1, 3, 3))
	fmt.Println(gs.Bounds(), len(gs.(*image.Gray).Pix), gs.At(2, 2))
	g.Set(1, 1, color.White)
	fmt.Println(g.At(1, 1))
	y := image.NewYCbCr(image.Rect(0, 0, 6, 4), image.YCbCrSubsampleRatio420)
	for i := range y.Y {
		y.Y[i] = uint8(i * 9)
	}
	ys := y.SubImage(image.Rect(2, 1, 6, 3)).(*image.YCbCr)
	fmt.Println(ys.Rect, len(ys.Y), len(ys.Cb), ys.YStride, ys.CStride, ys.Y[:3])
	empty := m.SubImage(image.Rect(20, 20, 30, 30))
	fmt.Println(empty.Bounds(), len(empty.(*image.RGBA).Pix))
}
