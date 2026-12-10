//go:build gbc

package image

// Owned returns an independent, lifetime-free copy of m, a sub-image
// (GBC only: the translator calls it for //gbc:clone on a SubImage call,
// docs/design/0081-image.md decision 1 (A)). The copy may be stored and
// written; writes reach neither m nor its parent. m is one of this
// package's image types (SubImage returns nothing else); any other
// dynamic type panics.
func Owned[a lifetime](m Image[a]) Image {
	switch p := m.(type) {
	case *RGBA:
		return &RGBA{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *RGBA64:
		return &RGBA64{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *NRGBA:
		return &NRGBA{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *NRGBA64:
		return &NRGBA64{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *Alpha:
		return &Alpha{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *Alpha16:
		return &Alpha16{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *Gray:
		return &Gray{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *Gray16:
		return &Gray16{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *CMYK:
		return &CMYK{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect}
	case *Paletted:
		return &Paletted{Pix: clone(p.Pix), Stride: p.Stride, Rect: p.Rect, Palette: clone(p.Palette)}
	case *YCbCr:
		return &YCbCr{Y: clone(p.Y), Cb: clone(p.Cb), Cr: clone(p.Cr), YStride: p.YStride, CStride: p.CStride, SubsampleRatio: p.SubsampleRatio, Rect: p.Rect}
	case *NYCbCrA:
		return &NYCbCrA{YCbCr: YCbCr{Y: clone(p.Y), Cb: clone(p.Cb), Cr: clone(p.Cr), YStride: p.YStride, CStride: p.CStride, SubsampleRatio: p.SubsampleRatio, Rect: p.Rect}, A: clone(p.A), AStride: p.AStride}
	}
	panic("image: Owned of an image that is not a sub-image of this package")
}
