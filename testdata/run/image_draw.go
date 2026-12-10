// gocompat

package main

// image/draw over borrowed interfaces (M82 T2, docs/design/0081-image.md
// decision 2): draw.Draw lends dst mutably and src (and a mask) shared;
// user code draws one image onto another, composites a sprite through a
// mask, and type-switches on its draw.Image destination to take a fast
// path for *image.RGBA.

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
)

// clear fills dst with c, through Pix for an *image.RGBA and through Set
// otherwise.
func clear(dst draw.Image, c color.RGBA) string {
	switch d := dst.(type) {
	case *image.RGBA:
		for i := 0; i < len(d.Pix); i += 4 {
			d.Pix[i], d.Pix[i+1], d.Pix[i+2], d.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		return "rgba"
	default:
		b := dst.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				dst.Set(x, y, c)
			}
		}
		return "set"
	}
}

func row(m image.Image, y int) string {
	s := ""
	b := m.Bounds()
	for x := b.Min.X; x < b.Max.X; x++ {
		r, g, bb, a := m.At(x, y).RGBA()
		s += fmt.Sprintf(" %02x%02x%02x%02x", r>>8, g>>8, bb>>8, a>>8)
	}
	return s
}

func main() {
	canvas := image.NewRGBA(image.Rect(0, 0, 8, 4))
	fmt.Println(clear(canvas, color.RGBA{0, 0, 80, 255}))
	gray := image.NewGray(image.Rect(0, 0, 8, 4))
	fmt.Println(clear(gray, color.RGBA{200, 200, 200, 255}))

	sprite := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			sprite.Set(x, y, color.NRGBA{255, uint8(80 * x), uint8(80 * y), uint8(100 + 50*x)})
		}
	}
	draw.Draw(canvas, image.Rect(1, 0, 4, 3), sprite, image.Point{}, draw.Over)
	mask := image.NewAlpha(image.Rect(0, 0, 3, 3))
	mask.Set(1, 1, color.Alpha{255})
	mask.Set(2, 2, color.Alpha{128})
	draw.DrawMask(canvas, image.Rect(5, 1, 8, 4), image.NewUniform(color.RGBA{0, 255, 0, 255}), image.Point{}, mask, image.Point{}, draw.Over)
	draw.Draw(gray, gray.Bounds(), canvas, image.Pt(0, 0), draw.Src)
	draw.DrawMask(gray, image.Rect(0, 3, 2, 4), image.White, image.Point{}, nil, image.Point{}, draw.Src) // a nil mask: opaque
	for y := 0; y < 4; y++ {
		fmt.Println(row(canvas, y), "|", row(gray, y))
	}
}
