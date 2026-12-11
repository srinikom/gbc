// gocompat

package main

// User image formats and color models (M82 T4, docs/design/0081-image.md
// decision 4 (a), "Amends 0013 and 0048"): image.RegisterFormat and
// color.ModelFunc take static function parameters, so a program
// registers named functions and function literals that capture nothing.
// Two formats are registered (one by named functions, one with a
// capture-free literal for DecodeConfig) and decoded through
// image.Decode and image.DecodeConfig from several goroutines; a
// color.ModelFunc model of a named function converts colors and is used
// by a decoded image.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"sync"
)

// The "gray4" format: the magic "G4", one byte each for the width and
// the height, then one byte per pixel (only the high 4 bits count).

func readHeader(r io.Reader) (int, int, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, 0, err
	}
	if h[0] != 'G' || h[1] != '4' {
		return 0, 0, errors.New("gray4: bad magic")
	}
	return int(h[2]), int(h[3]), nil
}

func decodeGray4(r io.Reader) (image.Image, error) {
	w, h, err := readHeader(r)
	if err != nil {
		return nil, err
	}
	m := image.NewGray(image.Rect(0, 0, w, h))
	br := bufio.NewReader(r)
	for i := 0; i < w*h; i++ {
		b, err := br.ReadByte()
		if err != nil {
			return nil, err
		}
		m.Pix[i] = b & 0xf0
	}
	return m, nil
}

func configGray4(r io.Reader) (image.Config, error) {
	w, h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: Gray4Model, Width: w, Height: h}, nil
}

// gray4 converts a color to 4-bit gray.
func gray4(c color.Color) color.Color {
	g := color.GrayModel.Convert(c).(color.Gray)
	return color.Gray{Y: g.Y & 0xf0}
}

// Gray4Model is a model of a named function.
var Gray4Model = color.ModelFunc(gray4)

// The "rev" format: the magic "RV" and a length byte, then a string
// stored reversed, decoded as a 1-pixel-high gray image.

func decodeRev(r io.Reader) (image.Image, error) {
	var h [3]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := int(h[2])
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	m := image.NewGray(image.Rect(0, 0, n, 1))
	for i := 0; i < n; i++ {
		m.Pix[i] = data[n-1-i]
	}
	return m, nil
}

func init() {
	image.RegisterFormat("gray4", "G4", decodeGray4, configGray4)
	image.RegisterFormat("rev", "RV??", decodeRev, func(r io.Reader) (image.Config, error) {
		var h [3]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return image.Config{}, err
		}
		return image.Config{ColorModel: color.GrayModel, Width: int(h[2]), Height: 1}, nil
	})
}

func describe(data []byte) string {
	m, name, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Sprintf("%s: error %v", name, err)
	}
	b := m.Bounds()
	s := fmt.Sprintf("%s %dx%d:", name, b.Dx(), b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g := color.GrayModel.Convert(m.At(x, y)).(color.Gray)
			s += fmt.Sprintf(" %02x", g.Y)
		}
	}
	return s
}

func main() {
	inputs := [][]byte{
		{'G', '4', 3, 2, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc},
		{'R', 'V', 4, 'd', 'c', 'b', 'a'},
		{'G', '4', 2, 2, 0xff},
		{'X', 'Y', 1, 1},
	}

	// decoded from several goroutines; results printed in input order
	type result struct {
		i int
		s string
	}
	ch := make(chan result, len(inputs))
	var wg sync.WaitGroup
	for i, in := range inputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- result{i, describe(in)}
		}()
	}
	wg.Wait()
	close(ch)
	results := make([]string, len(inputs))
	for r := range ch {
		results[r.i] = r.s
	}
	for _, s := range results {
		fmt.Println(s)
	}

	for _, in := range inputs[:2] {
		c, name, err := image.DecodeConfig(bytes.NewReader(in))
		fmt.Println(name, c.Width, c.Height, err)
	}

	// the ModelFunc model converts colors
	for _, c := range []color.Color{color.White, color.RGBA{R: 0x80, G: 0x40, B: 0x20, A: 0xff}, color.Gray{Y: 0x7f}} {
		fmt.Println(Gray4Model.Convert(c))
	}
	c, _, _ := image.DecodeConfig(bytes.NewReader(inputs[0]))
	fmt.Println(c.ColorModel.Convert(color.Gray{Y: 0x3c}))
}
