// gocompat

package main

// image, image/draw and the codecs together (M82 T7, docs/design/
// 0081-image.md): a picture is drawn, encoded as PNG, decoded through
// image.Decode, scaled down into a thumbnail (nearest neighbour, through
// the image.Image interface), a border drawn round it with draw.Draw and
// a Uniform source, and the thumbnail encoded as JPEG and GIF; each
// encoding is decoded back through image.Decode and image.DecodeConfig
// and its size, format and a checksum of its pixels printed.

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
)

// picture draws a 64x48 gradient with a disc in it.
func picture() *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			c := color.NRGBA{uint8(x * 4), uint8(y * 5), uint8(255 - x*2), 255}
			dx, dy := x-32, y-24
			if dx*dx+dy*dy < 200 {
				c = color.NRGBA{250, 220, 40, 255}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

// thumbnail scales src down to w x h by nearest neighbour.
func thumbnail(src image.Image, w, h int) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx := b.Min.X + x*b.Dx()/w
			sy := b.Min.Y + y*b.Dy()/h
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// border draws a frame of width 1 in c round m.
func border(m *image.RGBA, c color.Color) {
	b := m.Bounds()
	u := image.NewUniform(c)
	draw.Draw(m, image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+1), u, image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(b.Min.X, b.Max.Y-1, b.Max.X, b.Max.Y), u, image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(b.Min.X, b.Min.Y, b.Min.X+1, b.Max.Y), u, image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(b.Max.X-1, b.Min.Y, b.Max.X, b.Max.Y), u, image.Point{}, draw.Src)
}

// sum is a CRC of every pixel's RGBA color.
func sum(m image.Image) uint32 {
	h := crc32.NewIEEE()
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := m.At(x, y).RGBA()
			h.Write([]byte{byte(r >> 8), byte(g >> 8), byte(bl >> 8), byte(a >> 8)})
		}
	}
	return h.Sum32()
}

// check decodes data back and prints what it holds.
func check(label string, data []byte) {
	cfg, name, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		fmt.Println(label, "config:", err)
		return
	}
	m, name2, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Println(label, "decode:", err)
		return
	}
	fmt.Printf("%s: %d bytes, crc %08x, %s/%s %dx%d, bounds %v, pixels %08x\n",
		label, len(data), crc32.ChecksumIEEE(data), name, name2, cfg.Width, cfg.Height, m.Bounds(), sum(m))
}

func main() {
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, picture()); err != nil {
		fmt.Println("png:", err)
		return
	}
	check("picture.png", pngBuf.Bytes())

	src, format, err := image.Decode(bytes.NewReader(pngBuf.Bytes()))
	if err != nil {
		fmt.Println("decode:", err)
		return
	}
	fmt.Println("decoded", format, src.Bounds())
	th := thumbnail(src, 16, 12)
	border(th, color.RGBA{0, 0, 0, 255})
	fmt.Printf("thumbnail %v pixels %08x\n", th.Bounds(), sum(th))

	for _, q := range []int{40, 90} {
		var jb bytes.Buffer
		if err := jpeg.Encode(&jb, th, &jpeg.Options{Quality: q}); err != nil {
			fmt.Println("jpeg:", err)
			return
		}
		check(fmt.Sprintf("thumb q%d.jpg", q), jb.Bytes())
	}
	var gb bytes.Buffer
	if err := gif.Encode(&gb, th, nil); err != nil {
		fmt.Println("gif:", err)
		return
	}
	check("thumb.gif", gb.Bytes())
	var pb bytes.Buffer
	if err := png.Encode(&pb, th); err != nil {
		fmt.Println("png:", err)
		return
	}
	check("thumb.png", pb.Bytes())
}
