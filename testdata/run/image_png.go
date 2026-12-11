// gocompat

package main

// image/png and image's format table (M82 T3, docs/design/0081-image.md
// decisions 4 and 6): a PNG embedded in the program is decoded by a
// package-level initializer through image.Decode (png's init has
// registered its codec by then); an image is encoded, decoded back
// through image.Decode and image.DecodeConfig, and its pixels compared;
// an unknown format and a corrupt PNG give Go's errors.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// iconPNG is a 4x3 NRGBA PNG.
var iconPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x04, 0x00, 0x00, 0x00, 0x03,
	0x08, 0x06, 0x00, 0x00, 0x00, 0xb4, 0xf4, 0xae, 0xc6, 0x00, 0x00, 0x00,
	0x42, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x62, 0x62, 0x10, 0xd5, 0xb2,
	0x0f, 0xc9, 0xac, 0x9b, 0xbc, 0x62, 0xef, 0xa5, 0xe7, 0x7f, 0x04, 0xd5,
	0xac, 0x19, 0x02, 0x52, 0xab, 0xfa, 0x97, 0xec, 0x3c, 0xf7, 0xf8, 0x07,
	0xaf, 0x92, 0xb9, 0x4f, 0x62, 0x59, 0x37, 0xc3, 0x82, 0xad, 0xa7, 0xee,
	0x7f, 0xe1, 0x94, 0x33, 0xf6, 0x88, 0x2d, 0x6a, 0x9f, 0xb3, 0xf1, 0xd8,
	0x6d, 0x40, 0x00, 0x00, 0x00, 0xff, 0xff, 0x31, 0x97, 0x17, 0x8b, 0x3a,
	0xf5, 0xfa, 0xc2, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

// icon is decoded when the program starts.
var icon = decodeIcon()

// iconData is what the program keeps of the icon.
type iconData struct {
	bounds image.Rectangle
	pix    []byte
}

func decodeIcon() iconData {
	m := decodePNG(iconPNG)
	n := m.(*image.NRGBA)
	return iconData{n.Bounds(), append([]byte(nil), n.Pix...)}
}

func decodePNG(b []byte) image.Image {
	m, format, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	if format != "png" {
		panic("format " + format)
	}
	return m
}

// sameColor reports whether two colors have the same RGBA values.
func sameColor(a, b color.Color) bool {
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

func main() {
	fmt.Println("icon:", icon.bounds, len(icon.pix), "bytes")
	for i := 0; i < len(icon.pix); i += 4 {
		fmt.Printf(" %02x%02x%02x/%02x", icon.pix[i], icon.pix[i+1], icon.pix[i+2], icon.pix[i+3])
		if i%16 == 12 {
			fmt.Println()
		}
	}

	// encode a gradient, decode it back
	m := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			m.Set(x, y, color.NRGBA{uint8(x * 16), uint8(y * 32), 200, uint8(255 - x*8)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, m); err != nil {
		fmt.Println("encode:", err)
		return
	}
	fmt.Println("encoded:", buf.Len(), "bytes")
	cfg, format, err := image.DecodeConfig(bytes.NewReader(buf.Bytes()))
	fmt.Println("config:", format, cfg.Width, cfg.Height, err)
	back, format, err := image.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		fmt.Println("decode:", err)
		return
	}
	same := true
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			if !sameColor(back.At(x, y), m.At(x, y)) {
				same = false
			}
		}
	}
	fmt.Println("decoded:", format, back.Bounds(), "same pixels:", same)

	// the best compression is no larger than the default
	var best bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&best, m); err != nil {
		fmt.Println("encode:", err)
		return
	}
	fmt.Println("best compression smaller or equal:", best.Len() <= buf.Len())

	// errors
	_, format, err = image.Decode(bytes.NewReader([]byte("not an image")))
	fmt.Printf("unknown: %q %v\n", format, err)
	bad := append([]byte(nil), iconPNG...)
	bad[len(bad)-20] ^= 0xff
	_, err = png.Decode(bytes.NewReader(bad))
	fmt.Println("corrupt:", err)
	_, err = png.Decode(bytes.NewReader(iconPNG[:40]))
	fmt.Println("truncated:", err)
}
