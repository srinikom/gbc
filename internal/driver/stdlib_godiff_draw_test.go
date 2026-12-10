package driver_test

import "testing"

// TestStdDifferentialDraw: image/draw and image/internal/imageutil (M82
// T2), lowered from Go's source. DrawMask from every source type
// (RGBA, NRGBA, Gray, CMYK, RGBA64, NRGBA64, Paletted, Alpha, Gray16,
// YCbCr at every subsample ratio, opaque and translucent Uniforms) with
// every mask (none, Alpha, Gray, NRGBA, Uniform, Opaque, Transparent),
// Over and Src, four rectangles (inside, clipped on every side, one
// pixel, empty) and shifted source and mask points, onto RGBA, NRGBA,
// NRGBA64, RGBA64, Gray, Paletted, CMYK and a draw.Image that is not an
// RGBA64Image (the generic path): a CRC of the destination's pixels;
// Draw, Op.Draw and a Drawer value; FloydSteinberg onto Paletted images
// (Plan9 and a three-color palette, a clipped rectangle) and onto a Gray
// image; a nil mask literal: the colors and the raw Pix bytes of each
// destination equal to go run's.
func TestStdDifferentialDraw(t *testing.T) {
	goDiffRun(t, drawProg)
}

const drawProg = `package main

import (
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
)

type rng struct{ s uint32 }

func (r *rng) next() uint32 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 17
	r.s ^= r.s << 5
	return r.s
}

func fill(m draw.Image, seed uint32) {
	r := rng{seed}
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			v := r.next()
			a := uint8(v >> 24)
			if v&3 == 0 {
				a = 255
			}
			m.Set(x, y, color.NRGBA{uint8(v), uint8(v >> 8), uint8(v >> 16), a})
		}
	}
}

// pix summarizes an image's pixels.
func pix(m image.Image) string {
	h := crc32.NewIEEE()
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, a := m.At(x, y).RGBA()
			h.Write([]byte{byte(r >> 8), byte(r), byte(g >> 8), byte(g), byte(bb >> 8), byte(bb), byte(a >> 8), byte(a)})
		}
	}
	var raw uint32
	switch m := m.(type) {
	case *image.RGBA:
		raw = crc32.ChecksumIEEE(m.Pix)
	case *image.NRGBA:
		raw = crc32.ChecksumIEEE(m.Pix)
	case *image.RGBA64:
		raw = crc32.ChecksumIEEE(m.Pix)
	case *image.NRGBA64:
		raw = crc32.ChecksumIEEE(m.Pix)
	case *image.Gray:
		raw = crc32.ChecksumIEEE(m.Pix)
	case *image.CMYK:
		raw = crc32.ChecksumIEEE(m.Pix)
	case *image.Paletted:
		raw = crc32.ChecksumIEEE(m.Pix)
	}
	return fmt.Sprintf("%08x/%08x", h.Sum32(), raw)
}

func srcs(seed uint32) []image.Image {
	r := image.Rect(-3, 2, 13, 14)
	rgba := image.NewRGBA(r)
	fill(rgba, seed)
	nrgba := image.NewNRGBA(r)
	fill(nrgba, seed+1)
	gray := image.NewGray(r)
	fill(gray, seed+2)
	cmyk := image.NewCMYK(r)
	fill(cmyk, seed+3)
	rgba64 := image.NewRGBA64(r)
	fill(rgba64, seed+4)
	nrgba64 := image.NewNRGBA64(r)
	fill(nrgba64, seed+5)
	pal := image.NewPaletted(r, palette.Plan9)
	fill(pal, seed+6)
	alpha := image.NewAlpha(r)
	fill(alpha, seed+7)
	gray16 := image.NewGray16(r)
	fill(gray16, seed+8)
	var out []image.Image
	out = append(out, rgba, nrgba, gray, cmyk, rgba64, nrgba64, pal, alpha, gray16)
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410} {
		y := image.NewYCbCr(r, ratio)
		rr := rng{seed + uint32(ratio) + 20}
		for i := range y.Y {
			y.Y[i] = uint8(rr.next())
		}
		for i := range y.Cb {
			y.Cb[i] = uint8(rr.next())
			y.Cr[i] = uint8(rr.next())
		}
		out = append(out, y)
	}
	//gbc:clone
	out = append(out, image.NewUniform(color.RGBA{10, 200, 30, 255}), image.NewUniform(color.NRGBA{200, 100, 50, 128}), image.Transparent, image.Opaque)
	return out
}

func masks() []image.Image {
	r := image.Rect(0, 0, 20, 20)
	a := image.NewAlpha(r)
	fill(a, 99)
	g := image.NewGray(r)
	fill(g, 98)
	n := image.NewNRGBA(r)
	fill(n, 97)
	//gbc:clone
	return []image.Image{nil, a, g, n, image.NewUniform(color.Alpha{128}), image.Opaque, image.Transparent}
}

// slow is a draw.Image that is not an RGBA64Image: the generic path.
type slow struct{ m *image.RGBA }

func (s *slow) ColorModel() color.Model     { return s.m.ColorModel() }
func (s *slow) Bounds() image.Rectangle     { return s.m.Bounds() }
func (s *slow) At(x, y int) color.Color     { return s.m.At(x, y) }
func (s *slow) Set(x, y int, c color.Color) { s.m.Set(x, y, c) }

func dsts(seed uint32) []draw.Image {
	r := image.Rect(0, 0, 10, 9)
	rgba := image.NewRGBA(r)
	fill(rgba, seed)
	nrgba := image.NewNRGBA(r)
	fill(nrgba, seed+1)
	nrgba64 := image.NewNRGBA64(r)
	fill(nrgba64, seed+2)
	rgba64 := image.NewRGBA64(r)
	fill(rgba64, seed+3)
	gray := image.NewGray(r)
	fill(gray, seed+4)
	pal := image.NewPaletted(r, palette.WebSafe)
	fill(pal, seed+5)
	cmyk := image.NewCMYK(r)
	fill(cmyk, seed+6)
	sl := image.NewRGBA(r)
	fill(sl, seed+7)
	return []draw.Image{rgba, nrgba, nrgba64, rgba64, gray, pal, cmyk, &slow{sl}}
}

func main() {
	ss := srcs(1)
	ms := masks()
	rects := []image.Rectangle{image.Rect(1, 1, 8, 7), image.Rect(-5, -5, 30, 30), image.Rect(3, 2, 4, 3), image.Rect(5, 5, 5, 9)}
	pts := []image.Point{image.Pt(0, 3), image.Pt(-2, 5), image.Pt(4, 4)}
	n := 0
	for si := range ss {
		for mi := range ms {
			for _, op := range []draw.Op{draw.Over, draw.Src} {
				for ri, r := range rects {
					ds := dsts(uint32(si*7 + mi))
					for di := range ds {
						draw.DrawMask(ds[di], r, ss[si], pts[ri%len(pts)], ms[mi], pts[(ri+1)%len(pts)], op)
						fmt.Print(pix(ds[di]), " ")
						n++
					}
					fmt.Println(si, mi, op, ri)
				}
			}
		}
	}
	// a nil mask literal (lent as a nil interface) and m.Bounds() read
	// while m is lent
	for si := range ss {
		ds := dsts(9)
		for di := range ds {
			draw.DrawMask(ds[di], ds[di].Bounds(), ss[si], image.Pt(-1, 3), nil, image.Point{}, draw.Over)
			fmt.Print(pix(ds[di]), " ")
		}
		fmt.Println("nilmask", si)
	}
	// Draw, Op.Draw and the Drawer interface
	for si := range ss {
		ds := dsts(5)
		for di := range ds {
			draw.Draw(ds[di], image.Rect(2, 1, 9, 8), ss[si], image.Pt(0, 3), draw.Over)
			draw.Src.Draw(ds[di], image.Rect(0, 0, 3, 3), ss[si], image.Pt(1, 4))
			var d draw.Drawer = draw.Over
			d.Draw(ds[di], image.Rect(5, 5, 9, 9), ss[si], image.Pt(2, 2))
			fmt.Print(pix(ds[di]), " ")
		}
		fmt.Println("draw", si)
	}
	// FloydSteinberg onto a Paletted and onto an RGBA image
	for si := range ss {
		p := image.NewPaletted(image.Rect(0, 0, 12, 10), palette.Plan9)
		draw.FloydSteinberg.Draw(p, p.Bounds(), ss[si], image.Pt(-3, 2))
		q := image.NewPaletted(image.Rect(0, 0, 12, 10), color.Palette{color.Black, color.White, color.RGBA{255, 0, 0, 255}})
		draw.FloydSteinberg.Draw(q, image.Rect(2, 2, 10, 9), ss[si], image.Pt(0, 4))
		g := image.NewGray(image.Rect(0, 0, 12, 10))
		draw.FloydSteinberg.Draw(g, g.Bounds(), ss[si], image.Pt(-3, 2))
		fmt.Println("fs", si, pix(p), p.Pix[:12], pix(q), pix(g))
	}
	fmt.Println(n)
}
`
