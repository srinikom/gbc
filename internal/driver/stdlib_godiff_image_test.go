package driver_test

import "testing"

// TestStdDifferentialImage: image, image/color and image/color/palette
// (M82 T1), lowered from Go's source. Every image type: New*, Set
// through a draw.Image-shaped interface, At over the bounds and one
// pixel around them, RGBA64At, SetRGBA64 (in and out of bounds), the
// type-specific accessors, PixOffset, Opaque, len(Pix) and Stride;
// SubImage reads (bounds, At, Pix bytes, strides and lengths, empty
// intersections); YCbCr and NYCbCrA at every subsample ratio (plane
// lengths, strides, YOffset, COffset, AOffset); Rectangle and Point
// arithmetic and String; Uniform and Config; every model's Convert of
// a grid of colors of every type; RGBToYCbCr, YCbCrToRGB, RGBToCMYK,
// CMYKToRGB; Palette.Index and Convert over palette.Plan9, WebSafe and
// a small palette: output equal to go run's.
func TestStdDifferentialImage(t *testing.T) {
	goDiffRun(t, imageProg)
}

const imageProg = `package main

import (
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
)

// settable is draw.Image's shape.
type settable interface {
	image.Image
	//gbc:mut
	Set(x, y int, c color.Color)
}

// rgba64Settable is draw.RGBA64Image's shape.
type rgba64Settable interface {
	image.RGBA64Image
	//gbc:mut
	Set(x, y int, c color.Color)
	//gbc:mut
	SetRGBA64(x, y int, c color.RGBA64)
}

var grid = []color.Color{
	color.RGBA{0, 0, 0, 0}, color.RGBA{255, 255, 255, 255}, color.RGBA{200, 100, 50, 255}, color.RGBA{40, 30, 20, 128},
	color.RGBA64{0x1234, 0x5678, 0x9abc, 0xffff}, color.RGBA64{0x1000, 0x2000, 0x3000, 0x4000},
	color.NRGBA{10, 200, 30, 77}, color.NRGBA64{0xffff, 0x8000, 0x0001, 0x7fff},
	color.Alpha{99}, color.Alpha16{0xabcd}, color.Gray{77}, color.Gray16{0xbeef},
	color.YCbCr{100, 120, 140}, color.NYCbCrA{color.YCbCr{30, 200, 60}, 90}, color.CMYK{10, 20, 30, 40},
	color.Black, color.White, color.Transparent, color.Opaque,
}

func models() []color.Model {
	return []color.Model{color.RGBAModel, color.RGBA64Model, color.NRGBAModel, color.NRGBA64Model,
		color.AlphaModel, color.Alpha16Model, color.GrayModel, color.Gray16Model, color.YCbCrModel,
		color.NYCbCrAModel, color.CMYKModel}
}

func paint(m settable) {
	b := m.Bounds()
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			m.Set(x, y, grid[i%len(grid)])
			i++
		}
	}
}

func dump(name string, m image.Image) {
	b := m.Bounds()
	fmt.Printf("%s %v %T", name, b, m.ColorModel().Convert(color.RGBA{1, 2, 3, 4}))
	for y := b.Min.Y - 1; y <= b.Max.Y; y++ {
		for x := b.Min.X - 1; x <= b.Max.X; x++ {
			r, g, bb, a := m.At(x, y).RGBA()
			fmt.Printf(" %x.%x.%x.%x", r, g, bb, a)
		}
	}
	fmt.Println()
	if r, ok := m.(image.RGBA64Image); ok {
		c := r.RGBA64At(b.Min.X+1, b.Min.Y+1)
		fmt.Println(" rgba64at", c)
	}
	if o, ok := m.(interface{ Opaque() bool }); ok {
		fmt.Println(" opaque", o.Opaque())
	}
}

func setRGBA64(m rgba64Settable) {
	b := m.Bounds()
	m.SetRGBA64(b.Min.X, b.Min.Y, color.RGBA64{0x8000, 0x4000, 0x2000, 0xffff})
	m.SetRGBA64(b.Max.X-1, b.Max.Y-1, color.RGBA64{0x100, 0x200, 0x300, 0x400})
	m.SetRGBA64(b.Max.X+5, b.Max.Y, color.RGBA64{1, 2, 3, 4})
	m.Set(b.Min.X-1, b.Min.Y, color.White)
}

func main() {
	r := image.Rect(-2, 1, 3, 4)
	sr := image.Rect(-1, 2, 2, 4)

	{
		m := image.NewRGBA(r)
		paint(m)
		dump("RGBA", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.RGBAAt(0, 2), m.Pix[:16])
		sub := m.SubImage(sr)
		s := sub.(*image.RGBA)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix[:8], s.Pix[len(s.Pix)-4:], s.PixOffset(0, 3))
		dump(" sub", sub)
		setRGBA64(m)
		m.SetRGBA(0, 1, color.RGBA{9, 8, 7, 6})
		dump("RGBA'", m)
	}
	{
		m := image.NewRGBA64(r)
		paint(m)
		dump("RGBA64", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.RGBA64At(0, 2), m.Pix[:16])
		sub := m.SubImage(sr)
		s := sub.(*image.RGBA64)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix[:8])
		dump(" sub", sub)
		setRGBA64(m)
		dump("RGBA64'", m)
	}
	{
		m := image.NewNRGBA(r)
		paint(m)
		dump("NRGBA", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.NRGBAAt(0, 2), m.Pix[:16])
		sub := m.SubImage(sr)
		s := sub.(*image.NRGBA)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix[:8])
		dump(" sub", sub)
		setRGBA64(m)
		m.SetNRGBA(0, 1, color.NRGBA{9, 8, 7, 6})
		dump("NRGBA'", m)
	}
	{
		m := image.NewNRGBA64(r)
		paint(m)
		dump("NRGBA64", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.NRGBA64At(0, 2))
		sub := m.SubImage(sr)
		s := sub.(*image.NRGBA64)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix[:8])
		dump(" sub", sub)
		setRGBA64(m)
		dump("NRGBA64'", m)
	}
	{
		m := image.NewAlpha(r)
		paint(m)
		dump("Alpha", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.AlphaAt(0, 2), m.Pix)
		sub := m.SubImage(sr)
		s := sub.(*image.Alpha)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix)
		dump(" sub", sub)
		setRGBA64(m)
		dump("Alpha'", m)
	}
	{
		m := image.NewAlpha16(r)
		paint(m)
		dump("Alpha16", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.Alpha16At(0, 2))
		sub := m.SubImage(sr)
		s := sub.(*image.Alpha16)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix)
		dump(" sub", sub)
		setRGBA64(m)
		dump("Alpha16'", m)
	}
	{
		m := image.NewGray(r)
		paint(m)
		dump("Gray", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.GrayAt(0, 2), m.Pix)
		sub := m.SubImage(sr)
		s := sub.(*image.Gray)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix)
		dump(" sub", sub)
		setRGBA64(m)
		dump("Gray'", m)
	}
	{
		m := image.NewGray16(r)
		paint(m)
		dump("Gray16", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.Gray16At(0, 2))
		sub := m.SubImage(sr)
		s := sub.(*image.Gray16)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix)
		dump(" sub", sub)
		setRGBA64(m)
		dump("Gray16'", m)
	}
	{
		m := image.NewCMYK(r)
		paint(m)
		dump("CMYK", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.CMYKAt(0, 2))
		sub := m.SubImage(sr)
		s := sub.(*image.CMYK)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix[:8])
		dump(" sub", sub)
		setRGBA64(m)
		dump("CMYK'", m)
	}
	{
		m := image.NewPaletted(r, palette.WebSafe)
		paint(m)
		dump("Paletted", m)
		fmt.Println(len(m.Pix), m.Stride, m.PixOffset(0, 2), m.ColorIndexAt(0, 2), m.Pix)
		sub := m.SubImage(sr)
		s := sub.(*image.Paletted)
		fmt.Println(" sub", s.Rect, len(s.Pix), s.Stride, s.Pix, len(s.Palette))
		dump(" sub", sub)
		setRGBA64(m)
		m.SetColorIndex(0, 2, 7)
		dump("Paletted'", m)
		e := image.NewPaletted(r, nil)
		fmt.Println(e.At(0, 2), e.Opaque())
		p2 := image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{color.RGBA{1, 2, 3, 255}, color.Gray{9}})
		fmt.Println(p2.Opaque(), p2.ColorModel().Convert(color.White))
	}
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422,
		image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410} {
		m := image.NewYCbCr(image.Rect(-3, 1, 6, 6), ratio)
		for i := range m.Y {
			m.Y[i] = uint8(i * 7)
		}
		for i := range m.Cb {
			m.Cb[i] = uint8(i * 11)
			m.Cr[i] = uint8(255 - i*5)
		}
		fmt.Println(ratio, len(m.Y), len(m.Cb), len(m.Cr), cap(m.Y), cap(m.Cb), m.YStride, m.CStride, m.YOffset(2, 3), m.COffset(2, 3), m.YCbCrAt(2, 3))
		dump("YCbCr", m)
		sub := m.SubImage(image.Rect(-1, 2, 4, 5))
		s := sub.(*image.YCbCr)
		fmt.Println(" sub", s.Rect, len(s.Y), len(s.Cb), len(s.Cr), s.YStride, s.CStride, s.Y[:4], s.Cb[:2])
		dump(" sub", sub)
		n := image.NewNYCbCrA(image.Rect(0, 0, 5, 3), ratio)
		for i := range n.A {
			n.A[i] = uint8(i * 30)
			n.Y[i] = uint8(i * 9)
		}
		fmt.Println(len(n.A), n.AStride, n.AOffset(2, 1), n.NYCbCrAAt(2, 1), n.Opaque())
		dump("NYCbCrA", n)
		ns := n.SubImage(image.Rect(1, 1, 4, 3))
		fmt.Println(" sub", ns.Bounds(), len(ns.(*image.NYCbCrA).A))
		dump(" sub", ns)
		fmt.Println(m.SubImage(image.Rect(50, 50, 60, 60)).Bounds())
	}
	// geometry
	p, q := image.Pt(3, -4), image.Pt(-7, 9)
	fmt.Println(p.Add(q), p.Sub(q), p.Mul(3), p.Div(2), p.In(image.Rect(0, -5, 4, 0)), p.Mod(image.Rect(1, 1, 4, 5)), p.Eq(q), p.String(), image.ZP)
	a, b := image.Rect(5, 1, -2, 7), image.Rect(0, 0, 3, 3)
	fmt.Println(a, a.Dx(), a.Dy(), a.Size(), a.Add(p), a.Sub(p), a.Inset(2), a.Inset(10), a.Intersect(b), a.Union(b), a.Empty(), a.Eq(b), a.Overlaps(b), b.In(a), a.Canon(), a.At(0, 3), a.Bounds(), a.RGBA64At(9, 9))
	fmt.Println(image.Rectangle{}.Union(b), b.Intersect(image.Rect(10, 10, 11, 11)), image.ZR.Empty(), b.String())
	// Uniform and Config
	u := image.NewUniform(color.RGBA{1, 2, 3, 255})
	fmt.Println(u.Bounds(), u.At(100, -5), u.Opaque(), u.RGBA64At(0, 0), image.Black.At(0, 0), image.White.Opaque(), image.Transparent.Opaque(), image.Opaque.C)
	fmt.Println(u.Convert(color.White), u.ColorModel().Convert(color.Black))
	cfg := image.Config{ColorModel: color.GrayModel, Width: 3, Height: 4}
	fmt.Println(cfg.Width, cfg.Height, cfg.ColorModel.Convert(color.White))
	// color conversions between every model
	ms := models()
	for i := range ms {
		for j := range grid {
			d := ms[i].Convert(grid[j])
			r, g, b, a := d.RGBA()
			fmt.Printf("%T:%v:%x.%x.%x.%x ", d, d, r, g, b, a)
		}
		fmt.Println()
	}
	for j := range grid {
		r, g, b, _ := grid[j].RGBA()
		y, cb, cr := color.RGBToYCbCr(uint8(r>>8), uint8(g>>8), uint8(b>>8))
		rr, gg, bb := color.YCbCrToRGB(y, cb, cr)
		cc, mm, yy, kk := color.RGBToCMYK(uint8(r>>8), uint8(g>>8), uint8(b>>8))
		r2, g2, b2 := color.CMYKToRGB(cc, mm, yy, kk)
		fmt.Println(y, cb, cr, rr, gg, bb, cc, mm, yy, kk, r2, g2, b2)
	}
	for _, pal := range []color.Palette{palette.Plan9, palette.WebSafe, {color.Black, color.White, color.RGBA{255, 0, 0, 255}}} {
		for j := range grid {
			fmt.Print(pal.Index(grid[j]), pal.Convert(grid[j]), " ")
		}
		fmt.Println(len(pal))
	}
	fmt.Println(color.Palette(nil).Convert(color.White) == nil, palette.Plan9[0], palette.Plan9[255], palette.WebSafe[100], len(palette.Plan9), len(palette.WebSafe))
}
`
