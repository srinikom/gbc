package driver_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"path/filepath"
	"runtime"
	"testing"
)

// TestStdDifferentialJPEG: image/jpeg (M82 T6), lowered from Go's
// source. image/testdata's JPEGs (baseline and progressive; 4:4:4,
// 4:2:2, 4:2:0, 4:4:0, 4:1:1 and 4:1:0 subsampling; grayscale; CMYK
// (Adobe); RGB; restart intervals; separate DC progression; a truncated
// progressive file) through jpeg.Decode, jpeg.DecodeConfig, image.Decode
// and image.DecodeConfig (dynamic type, bounds, strides, plane lengths,
// subsample ratio, a CRC of every pixel's color and of each plane);
// truncated copies at 23 lengths and copies with one corrupted byte at
// 23 offsets of each (errors by type and text); RGBA, NRGBA, Gray,
// YCbCr (4:2:0 and 4:4:4), CMYK and Paletted images (bounds at and off
// the origin, sizes not multiples of 8 or 16) encoded at qualities 1,
// 50, 75, 100, 0, 101 and with nil Options byte for byte (length and
// CRC) and decoded back; an image too large; a writer failing after n
// bytes; an empty input: output equal to go run's.
func TestStdDifferentialJPEG(t *testing.T) {
	goDiffRun(t, jpegProg, filepath.Join(runtime.GOROOT(), "src", "image", "testdata"))
}

const jpegProg = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

type rng struct{ s uint32 }

func (r *rng) next() uint32 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 17
	r.s ^= r.s << 5
	return r.s
}

//gbc:param err=ref
func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	switch err.(type) {
	case jpeg.FormatError:
		return "FormatError: " + err.Error()
	case jpeg.UnsupportedError:
		return "UnsupportedError: " + err.Error()
	}
	return "error: " + err.Error()
}

func colors(m image.Image) uint32 {
	h := crc32.NewIEEE()
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, a := m.At(x, y).RGBA()
			h.Write([]byte{byte(r >> 8), byte(r), byte(g >> 8), byte(g), byte(bb >> 8), byte(bb), byte(a >> 8), byte(a)})
		}
	}
	return h.Sum32()
}

func summary(m image.Image) string {
	s := fmt.Sprintf("%v colors=%08x", m.Bounds(), colors(m))
	switch m := m.(type) {
	case *image.Gray:
		s += fmt.Sprintf(" Gray pix=%08x/%d/%d", crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride)
	case *image.YCbCr:
		s += fmt.Sprintf(" YCbCr %v y=%08x/%d/%d cb=%08x/%d cr=%08x/%d/%d", m.SubsampleRatio, crc32.ChecksumIEEE(m.Y), len(m.Y), m.YStride, crc32.ChecksumIEEE(m.Cb), len(m.Cb), crc32.ChecksumIEEE(m.Cr), len(m.Cr), m.CStride)
	case *image.RGBA:
		s += fmt.Sprintf(" RGBA pix=%08x/%d/%d", crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride)
	case *image.CMYK:
		s += fmt.Sprintf(" CMYK pix=%08x/%d/%d", crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride)
	default:
		s += " other"
	}
	return s
}

func model(cm color.Model) string {
	c := cm.Convert(color.NRGBA64{0x1234, 0x5678, 0x9abc, 0x8000})
	r, g, b, a := c.RGBA()
	return fmt.Sprintf("model %x %x %x %x", r, g, b, a)
}

func decodeAll(name string, data []byte, full bool) {
	m, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: Decode: %s\n", name, errText(err))
	} else {
		fmt.Printf("%s: Decode: %s\n", name, summary(m))
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: DecodeConfig: %s\n", name, errText(err))
	} else {
		fmt.Printf("%s: DecodeConfig: %dx%d %s\n", name, c.Width, c.Height, model(c.ColorModel))
	}
	if !full {
		return
	}
	m2, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: image.Decode %q: %s\n", name, format, errText(err))
	} else {
		fmt.Printf("%s: image.Decode %q: %s\n", name, format, summary(m2))
	}
	c2, format2, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: image.DecodeConfig %q: %s\n", name, format2, errText(err))
	} else {
		fmt.Printf("%s: image.DecodeConfig %q: %dx%d %s\n", name, format2, c2.Width, c2.Height, model(c2.ColorModel))
	}
}

// failWriter fails after n bytes.
type failWriter struct {
	mu sync.Mutex
	n  int
}

func (w *failWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(p) > w.n {
		k := w.n
		w.n = 0
		return k, errors.New("disk full")
	}
	w.n -= len(p)
	return len(p), nil
}

//gbc:param o=own
func encode(name string, m image.Image, o *jpeg.Options) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, m, o)
	fmt.Printf("%s: Encode: %s %d %08x\n", name, errText(err), buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))
	if err == nil {
		decodeAll(name+" back", buf.Bytes(), false)
	}
}

func images(r *rng, rect image.Rectangle) []image.Image {
	var out []image.Image
	rgba := image.NewRGBA(rect)
	nrgba := image.NewNRGBA(rect)
	gray := image.NewGray(rect)
	cmyk := image.NewCMYK(rect)
	pal := image.NewPaletted(rect, color.Palette{color.RGBA{0, 0, 0, 255}, color.RGBA{200, 10, 30, 255}, color.RGBA{20, 220, 90, 255}, color.RGBA{250, 250, 250, 255}})
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			v := r.next()
			c := color.RGBA{uint8(x*7 + int(v&15)), uint8(y*5 + int(v>>4&15)), uint8((x + y) * 3), 255}
			rgba.Set(x, y, c)
			nrgba.Set(x, y, color.NRGBA{c.R, c.G, c.B, uint8(v >> 8)})
			gray.Set(x, y, c)
			cmyk.Set(x, y, c)
			pal.SetColorIndex(x, y, uint8(v>>16)&3)
		}
	}
	out = append(out, rgba, nrgba, gray, cmyk, pal)
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio444} {
		ycc := image.NewYCbCr(rect, ratio)
		for i := range ycc.Y {
			ycc.Y[i] = uint8(r.next())
		}
		for i := range ycc.Cb {
			ycc.Cb[i] = uint8(r.next())
			ycc.Cr[i] = uint8(r.next())
		}
		out = append(out, ycc)
	}
	return out
}

func main() {
	dir := os.Args[1]
	files, _ := filepath.Glob(filepath.Join(dir, "*.jpeg"))
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Println(err)
			continue
		}
		name := filepath.Base(f)
		decodeAll(name, data, true)
		for i := 0; i < 23; i++ {
			n := len(data) * i / 23
			decodeAll(fmt.Sprintf("%s[:%d]", name, n), data[:n], false)
		}
		for i := 0; i < 23; i++ {
			off := (len(data) * i / 23) ^ 3
			if off >= len(data) {
				continue
			}
			c := make([]byte, len(data))
			copy(c, data)
			c[off] ^= 0x5a
			decodeAll(fmt.Sprintf("%s^%d", name, off), c, false)
		}
	}
	decodeAll("empty", []byte{}, true)
	decodeAll("soi only", []byte{0xff, 0xd8}, true)

	r := &rng{4242}
	for _, rect := range []image.Rectangle{image.Rect(0, 0, 16, 16), image.Rect(0, 0, 37, 23), image.Rect(3, 5, 22, 14), image.Rect(0, 0, 1, 1)} {
		for i, m := range images(r, rect) {
			for _, q := range []int{1, 50, 75, 100, 0, 101} {
				encode(fmt.Sprintf("%v img%d q=%d", rect, i, q), m, &jpeg.Options{Quality: q})
			}
			encode(fmt.Sprintf("%v img%d nil", rect, i), m, nil)
		}
	}
	encode("too large", image.NewGray(image.Rect(0, 0, 1<<16, 1)), nil)
	big := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for _, n := range []int{0, 10, 300, 2000} {
		err := jpeg.Encode(&failWriter{n: n}, big, nil)
		fmt.Printf("failing writer %d: %s\n", n, errText(err))
	}
	fmt.Println("done")
}
`

// jpegFuzzProg answers decode queries (hex input lines) with jpeg's
// results.
const jpegFuzzProg = `package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"os"
)

//gbc:param err=ref
func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	switch err.(type) {
	case jpeg.FormatError:
		return "FormatError: " + err.Error()
	case jpeg.UnsupportedError:
		return "UnsupportedError: " + err.Error()
	}
	return "error: " + err.Error()
}

func summary(m image.Image) string {
	h := crc32.NewIEEE()
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, a := m.At(x, y).RGBA()
			h.Write([]byte{byte(r >> 8), byte(r), byte(g >> 8), byte(g), byte(bb >> 8), byte(bb), byte(a >> 8), byte(a)})
		}
	}
	return fmt.Sprintf("%v %08x", b, h.Sum32())
}

func answer(data []byte) string {
	out := ""
	m, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		out += "decode " + errText(err) + "\n"
	} else {
		out += "decode " + summary(m) + "\n"
	}
	c, f, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		out += "config " + f + " " + errText(err) + "\n"
	} else {
		out += fmt.Sprintf("config %s %dx%d\n", f, c.Width, c.Height)
	}
	return out
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		fmt.Print(answer(data))
		fmt.Println(".")
	}
}
`

// goJPEGAnswer is the coproc's answer in Go.
func goJPEGAnswer(data []byte) string {
	errText := func(err error) string {
		if err == nil {
			return "<nil>"
		}
		switch err.(type) {
		case jpeg.FormatError:
			return "FormatError: " + err.Error()
		case jpeg.UnsupportedError:
			return "UnsupportedError: " + err.Error()
		}
		return "error: " + err.Error()
	}
	summary := func(m image.Image) string {
		h := crc32.NewIEEE()
		b := m.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bb, a := m.At(x, y).RGBA()
				h.Write([]byte{byte(r >> 8), byte(r), byte(g >> 8), byte(g), byte(bb >> 8), byte(bb), byte(a >> 8), byte(a)})
			}
		}
		return fmt.Sprintf("%v %08x", b, h.Sum32())
	}
	out := ""
	m, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		out += "decode " + errText(err) + "\n"
	} else {
		out += "decode " + summary(m) + "\n"
	}
	c, f, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		out += "config " + f + " " + errText(err) + "\n"
	} else {
		out += fmt.Sprintf("config %s %dx%d\n", f, c.Width, c.Height)
	}
	return out
}

// FuzzJPEG: image/jpeg decodes arbitrary bytes, through jpeg.Decode and
// image.DecodeConfig, to Go's image (bounds, a CRC of every pixel's
// color) or error (M82 T6). Inputs declaring more than 2^18 pixels are
// skipped (both would allocate them).
// Run with go test ./internal/driver -run '^$' -fuzz FuzzJPEG.
func FuzzJPEG(f *testing.F) {
	for _, s := range jpegFuzzSeeds() {
		f.Add(s)
	}
	c := startCoproc(f, "jpeg", jpegFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 8192 {
			return
		}
		if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width*cfg.Height > 1<<18 {
			return
		}
		got := c.ask(t, hex.EncodeToString(data))
		if want := goJPEGAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// jpegFuzzSeeds are small JPEGs made by Go's encoder: gray and color, at
// two qualities.
func jpegFuzzSeeds() [][]byte {
	var out [][]byte
	gray := image.NewGray(image.Rect(0, 0, 12, 9))
	rgba := image.NewRGBA(image.Rect(0, 0, 17, 10))
	for i := range gray.Pix {
		gray.Pix[i] = uint8(i * 7)
	}
	for i := range rgba.Pix {
		rgba.Pix[i] = uint8(i * 13)
	}
	for _, m := range []image.Image{gray, rgba} {
		for _, q := range []int{20, 90} {
			var buf bytes.Buffer
			jpeg.Encode(&buf, m, &jpeg.Options{Quality: q})
			out = append(out, buf.Bytes())
		}
	}
	return out
}

var _ = color.RGBA{}
