// Command image measures image/png and image/jpeg decoding and encoding
// and draw.Draw (M82 T7): a generated 1024x768 RGBA picture encoded and
// decoded as PNG and as JPEG (quality 75) several times, and composited
// with draw.Draw (Src and Over, RGBA onto RGBA, and the decoded YCbCr onto RGBA).
// Build it with `gbc build -release` and `go build` and compare
// (docs/performance.md); the sizes and checksums printed first must
// match.
package main

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"time"
)

const w, h = 1024, 768

// picture is a gradient with noise from a linear congruential generator
// (so that it neither compresses to nothing nor is incompressible).
func picture() *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	x := uint32(12345)
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			x = x*1664525 + 1013904223
			n := uint8(x>>28) * 2
			m.SetRGBA(px, py, color.RGBA{uint8(px/4) + n, uint8(py/3) + n, uint8((px+py)/8) + n, 255})
		}
	}
	return m
}

// sum is a CRC of the image's colors.
func sum(m image.Image) uint32 {
	c := crc32.NewIEEE()
	b := m.Bounds()
	var p [4]byte
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := m.At(x, y).RGBA()
			p[0], p[1], p[2], p[3] = byte(r>>8), byte(g>>8), byte(bl>>8), byte(a>>8)
			c.Write(p[:])
		}
	}
	return c.Sum32()
}

func mpix(n int, d time.Duration) float64 {
	return float64(n) * w * h / 1e6 / d.Seconds()
}

func main() {
	src := picture()
	fmt.Printf("picture %v crc %08x\n", src.Bounds(), sum(src))
	var times []string
	const rounds = 5

	var pngData []byte
	t0 := time.Now()
	for i := 0; i < rounds; i++ {
		var buf bytes.Buffer
		if err := png.Encode(&buf, src); err != nil {
			panic(err)
		}
		pngData = bytes.Clone(buf.Bytes())
	}
	t1 := time.Now()
	var pngSum uint32
	for i := 0; i < rounds; i++ {
		m, err := png.Decode(bytes.NewReader(pngData))
		if err != nil {
			panic(err)
		}
		if i == 0 {
			pngSum = sum(m)
		}
	}
	t2 := time.Now()
	fmt.Printf("png: %d bytes crc %08x, decoded crc %08x\n", len(pngData), crc32.ChecksumIEEE(pngData), pngSum)
	times = append(times, fmt.Sprintf("png: encode %.1f Mpixel/s, decode %.1f Mpixel/s", mpix(rounds, t1.Sub(t0)), mpix(rounds, t2.Sub(t1))))

	var jpegData []byte
	t0 = time.Now()
	for i := 0; i < rounds; i++ {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 75}); err != nil {
			panic(err)
		}
		jpegData = bytes.Clone(buf.Bytes())
	}
	t1 = time.Now()
	var jpegSum uint32
	var ycc image.Image // the decoded JPEG, a 4:2:0 YCbCr image
	for i := 0; i < rounds; i++ {
		m, err := jpeg.Decode(bytes.NewReader(jpegData))
		if err != nil {
			panic(err)
		}
		if i == 0 {
			jpegSum = sum(m)
		}
		ycc = m
	}
	t2 = time.Now()
	fmt.Printf("jpeg: %d bytes crc %08x, decoded crc %08x\n", len(jpegData), crc32.ChecksumIEEE(jpegData), jpegSum)
	times = append(times, fmt.Sprintf("jpeg: encode %.1f Mpixel/s, decode %.1f Mpixel/s", mpix(rounds, t1.Sub(t0)), mpix(rounds, t2.Sub(t1))))

	dst := image.NewRGBA(src.Bounds())
	half := image.NewRGBA(src.Bounds())
	draw.Draw(half, half.Bounds(), image.NewUniform(color.RGBA{0, 0, 128, 128}), image.Point{}, draw.Src)
	const drawRounds = 20
	t0 = time.Now()
	for i := 0; i < drawRounds; i++ {
		draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	}
	t1 = time.Now()
	for i := 0; i < drawRounds; i++ {
		draw.Draw(dst, dst.Bounds(), half, image.Point{}, draw.Over)
	}
	t2 = time.Now()
	for i := 0; i < drawRounds; i++ {
		draw.Draw(dst, dst.Bounds(), ycc, image.Point{}, draw.Src)
	}
	t3 := time.Now()
	fmt.Printf("draw: crc %08x\n", sum(dst))
	times = append(times, fmt.Sprintf("draw: RGBA Src %.1f, RGBA Over %.1f, YCbCr Src %.1f Mpixel/s", mpix(drawRounds, t1.Sub(t0)), mpix(drawRounds, t2.Sub(t1)), mpix(drawRounds, t3.Sub(t2))))
	for _, s := range times {
		fmt.Fprintln(os.Stderr, s)
	}
}
