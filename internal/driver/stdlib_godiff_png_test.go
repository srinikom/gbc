package driver_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestStdDifferentialPNG: image/png and image's format table (M82 T3),
// lowered from Go's source. Go's image/png testdata (pngsuite: basn*,
// ftbb*, every color type and bit depth, interlaced, palettes with tRNS,
// 16-bit; the bench images; the invalid-* files) and image/testdata's
// PNGs decoded through png.Decode, image.Decode, png.DecodeConfig and
// image.DecodeConfig (format name, bounds, dynamic type, color model or
// palette, a CRC of every pixel's color and of the raw Pix bytes, stride);
// truncated copies at 23 lengths and copies with one corrupted byte at 23
// offsets of each (errors by type and text); PNGs encoded from every image
// type (RGBA, NRGBA, RGBA64, NRGBA64 opaque and translucent, Gray, Gray16,
// Alpha, Alpha16, CMYK, YCbCr, Paletted with 2 to 256 colors and
// translucent entries, Plan9) at 1x1, 7x5, 33x9 and 160x120 and every
// CompressionLevel (and an unknown one), byte for byte (length and CRC),
// decoded back; an incompressible 300x200 image (several IDAT chunks,
// stored blocks at NoCompression); invalid sizes; a writer failing after
// n bytes; an EncoderBufferPool; a reader failing in the IDAT data with
// an error of its own whose text is png's (its type kept); an unknown and an empty input: output
// equal to go run's.
func TestStdDifferentialPNG(t *testing.T) {
	g := filepath.Join(runtime.GOROOT(), "src", "image")
	goDiffRun(t, pngProg, filepath.Join(g, "png", "testdata"), filepath.Join(g, "png", "testdata", "pngsuite"), filepath.Join(g, "testdata"))
}

const pngProg = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type rng struct{ s uint32 }

func (r *rng) next() uint32 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 17
	r.s ^= r.s << 5
	return r.s
}

// kind names an image's dynamic type.
func kind(m image.Image) string {
	switch m.(type) {
	case *image.RGBA:
		return "RGBA"
	case *image.NRGBA:
		return "NRGBA"
	case *image.RGBA64:
		return "RGBA64"
	case *image.NRGBA64:
		return "NRGBA64"
	case *image.Gray:
		return "Gray"
	case *image.Gray16:
		return "Gray16"
	case *image.Paletted:
		return "Paletted"
	case *image.Alpha:
		return "Alpha"
	case *image.Alpha16:
		return "Alpha16"
	case *image.CMYK:
		return "CMYK"
	case *image.YCbCr:
		return "YCbCr"
	}
	return "other"
}

// model describes a color model.
func model(cm color.Model) string {
	if p, ok := cm.(color.Palette); ok {
		h := crc32.NewIEEE()
		for _, c := range p {
			r, g, b, a := c.RGBA()
			h.Write([]byte{byte(r >> 8), byte(r), byte(g >> 8), byte(g), byte(b >> 8), byte(b), byte(a >> 8), byte(a)})
		}
		return fmt.Sprintf("palette[%d] %08x", len(p), h.Sum32())
	}
	c := cm.Convert(color.NRGBA64{0x1234, 0x5678, 0x9abc, 0x8000})
	r, g, b, a := c.RGBA()
	return fmt.Sprintf("model %x %x %x %x", r, g, b, a)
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
	var n, stride int
	switch m := m.(type) {
	case *image.RGBA:
		raw, n, stride = crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride
	case *image.NRGBA:
		raw, n, stride = crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride
	case *image.RGBA64:
		raw, n, stride = crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride
	case *image.NRGBA64:
		raw, n, stride = crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride
	case *image.Gray:
		raw, n, stride = crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride
	case *image.Gray16:
		raw, n, stride = crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride
	case *image.Paletted:
		raw, n, stride = crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride
	}
	return fmt.Sprintf("%s %v %s colors=%08x pix=%08x/%d/%d", kind(m), b, model(m.ColorModel()), h.Sum32(), raw, n, stride)
}

func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	switch err.(type) {
	case png.FormatError:
		return "FormatError: " + err.Error()
	case png.UnsupportedError:
		return "UnsupportedError: " + err.Error()
	}
	return "error: " + err.Error()
}

func decodeAll(name string, data []byte, full bool) {
	m, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: png.Decode: %s\n", name, errText(err))
	} else {
		fmt.Printf("%s: png.Decode: %s\n", name, pix(m))
	}
	if !full {
		return
	}
	m2, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: image.Decode %q: %s\n", name, format, errText(err))
	} else {
		fmt.Printf("%s: image.Decode %q: %s\n", name, format, pix(m2))
	}
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: png.DecodeConfig: %s\n", name, errText(err))
	} else {
		fmt.Printf("%s: png.DecodeConfig: %dx%d %s\n", name, c.Width, c.Height, model(c.ColorModel))
	}
	c2, format2, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: image.DecodeConfig %q: %s\n", name, format2, errText(err))
	} else {
		fmt.Printf("%s: image.DecodeConfig %q: %dx%d %s\n", name, format2, c2.Width, c2.Height, model(c2.ColorModel))
	}
}

// lyingReader reads data and then fails with an error of its own type
// whose text is a png FormatError's.
type lyingReader struct {
	mu   sync.Mutex
	data []byte
	n    int
}

func (r *lyingReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n >= len(r.data) {
		return 0, errors.New("png: invalid format: not enough pixel data")
	}
	k := copy(p, r.data[r.n:])
	r.n += k
	return k, nil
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

// pool is a png.EncoderBufferPool holding one buffer.
type pool struct {
	mu   sync.Mutex
	b    *png.EncoderBuffer
	gets int
}

func (p *pool) Get() *png.EncoderBuffer {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gets++
	//gbc:take
	b := p.b
	p.b = nil
	return b
}

func (p *pool) Put(b *png.EncoderBuffer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.b = b
}

func fill(r *rng, set func(x, y int, c color.NRGBA64), w, h int, opaque bool) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := r.next()
			a := uint16(v >> 16)
			if opaque || v&3 == 0 {
				a = 0xffff
			}
			if v&7 == 1 {
				a = 0
			}
			set(x, y, color.NRGBA64{uint16(v), uint16(v >> 5), uint16(v >> 11), a})
		}
	}
}

// images builds one image of each type.
func images(w, h int, seed uint32) []image.Image {
	var out []image.Image
	r := &rng{seed}
	for _, opaque := range []bool{true, false} {
		rgba := image.NewRGBA(image.Rect(1, 2, 1+w, 2+h))
		fill(r, func(x, y int, c color.NRGBA64) { rgba.Set(1+x, 2+y, c) }, w, h, opaque)
		out = append(out, rgba)
		nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
		fill(r, func(x, y int, c color.NRGBA64) { nrgba.Set(x, y, c) }, w, h, opaque)
		out = append(out, nrgba)
		rgba64 := image.NewRGBA64(image.Rect(0, 0, w, h))
		fill(r, func(x, y int, c color.NRGBA64) { rgba64.Set(x, y, c) }, w, h, opaque)
		out = append(out, rgba64)
		nrgba64 := image.NewNRGBA64(image.Rect(0, 0, w, h))
		fill(r, func(x, y int, c color.NRGBA64) { nrgba64.Set(x, y, c) }, w, h, opaque)
		out = append(out, nrgba64)
	}
	gray := image.NewGray(image.Rect(0, 0, w, h))
	fill(r, func(x, y int, c color.NRGBA64) { gray.Set(x, y, c) }, w, h, true)
	out = append(out, gray)
	gray16 := image.NewGray16(image.Rect(-3, -3, w-3, h-3))
	fill(r, func(x, y int, c color.NRGBA64) { gray16.Set(x-3, y-3, c) }, w, h, true)
	out = append(out, gray16)
	alpha := image.NewAlpha(image.Rect(0, 0, w, h))
	fill(r, func(x, y int, c color.NRGBA64) { alpha.Set(x, y, c) }, w, h, false)
	out = append(out, alpha)
	alpha16 := image.NewAlpha16(image.Rect(0, 0, w, h))
	fill(r, func(x, y int, c color.NRGBA64) { alpha16.Set(x, y, c) }, w, h, false)
	out = append(out, alpha16)
	cmyk := image.NewCMYK(image.Rect(0, 0, w, h))
	fill(r, func(x, y int, c color.NRGBA64) { cmyk.Set(x, y, c) }, w, h, true)
	out = append(out, cmyk)
	ycc := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for i := range ycc.Y {
		ycc.Y[i] = uint8(r.next())
	}
	for i := range ycc.Cb {
		ycc.Cb[i] = uint8(r.next())
		ycc.Cr[i] = uint8(r.next())
	}
	out = append(out, ycc)
	for _, n := range []int{2, 3, 4, 16, 17, 256} {
		var pal color.Palette
		for i := 0; i < n; i++ {
			v := r.next()
			a := uint8(255)
			if i%3 == 1 {
				a = uint8(v >> 24)
			}
			pal = append(pal, color.NRGBA{uint8(v), uint8(v >> 8), uint8(v >> 16), a})
		}
		p := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		for i := range p.Pix {
			p.Pix[i] = uint8(int(r.next()) % n)
		}
		out = append(out, p)
	}
	p9 := image.NewPaletted(image.Rect(0, 0, w, h), palette.Plan9)
	for i := range p9.Pix {
		p9.Pix[i] = uint8(r.next())
	}
	out = append(out, p9)
	return out
}

var levels = []png.CompressionLevel{png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression, 3}

func main() {
	// decoding the test images
	var files []string
	for _, dir := range os.Args[1:] {
		fs, _ := filepath.Glob(filepath.Join(dir, "*.png"))
		files = append(files, fs...)
	}
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Println(err)
			continue
		}
		name := filepath.Base(f)
		decodeAll(name, data, true)
		if strings.HasPrefix(name, "bench") {
			continue
		}
		// truncated and corrupted copies
		step := len(data)/23 + 1
		for n := 0; n < len(data); n += step {
			decodeAll(fmt.Sprintf("%s[:%d]", name, n), data[:n], n < 64)
		}
		for i := 8; i < len(data); i += step {
			c := append([]byte(nil), data...)
			c[i] ^= 0x41
			decodeAll(fmt.Sprintf("%s^%d", name, i), c, false)
		}
	}

	// encoding
	for _, sz := range [][2]int{{1, 1}, {7, 5}, {33, 9}, {160, 120}} {
		for i, m := range images(sz[0], sz[1], uint32(sz[0]*1000+sz[1])) {
			for _, lv := range levels {
				var buf bytes.Buffer
				enc := png.Encoder{CompressionLevel: lv}
				err := enc.Encode(&buf, m)
				ok := err == nil
				fmt.Printf("encode %dx%d #%d %s level %d: %s len=%d crc=%08x\n", sz[0], sz[1], i, kind(m), lv, errText(err), buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))
				if ok && sz[0] == 33 {
					back, err := png.Decode(bytes.NewReader(buf.Bytes()))
					if err != nil {
						fmt.Println("  decode back:", errText(err))
					} else {
						fmt.Println("  decode back:", pix(back))
					}
				}
			}
		}
	}
	// a large incompressible image: several IDAT chunks at every level
	big := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	r := &rng{7}
	for i := range big.Pix {
		big.Pix[i] = uint8(r.next())
	}
	for _, lv := range levels {
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: lv}
		err := enc.Encode(&buf, big)
		fmt.Printf("encode big level %d: %s len=%d crc=%08x\n", lv, errText(err), buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))
	}
	// invalid sizes, a failing writer, a buffer pool
	var buf bytes.Buffer
	fmt.Println("empty:", errText(png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 0, 5)))))
	for _, n := range []int{0, 5, 8, 20, 40, 100, 30000, 40000} {
		fmt.Printf("fail after %d: %s\n", n, errText(png.Encode(&failWriter{n: n}, big)))
	}
	p := &pool{}
	enc := png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: p}
	for i, m := range images(9, 4, 3) {
		buf.Reset()
		err := enc.Encode(&buf, m)
		fmt.Printf("pool #%d: %s crc=%08x\n", i, errText(err), crc32.ChecksumIEEE(buf.Bytes()))
	}
	// a reader failing with png's error text keeps its own error type
	// (the inflater returns the reader's error)
	buf.Reset()
	png.Encode(&buf, images(9, 4, 3)[0])
	whole := buf.Bytes()
	for _, cut := range []int{len(whole) / 2, len(whole) - 20, len(whole) - 14} {
		lr := lyingReader{data: append([]byte(nil), whole[:cut]...)}
		_, err := png.Decode(&lr)
		fmt.Printf("lying reader at %d: %s\n", cut, errText(err))
	}
	// an unknown format
	_, f, err := image.Decode(strings.NewReader("GIF89a not really"))
	fmt.Printf("unknown: %q %s\n", f, errText(err))
	_, f, err = image.Decode(strings.NewReader(""))
	fmt.Printf("empty input: %q %s\n", f, errText(err))
}
`

const pngFuzzProg = `package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
)

func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	switch err.(type) {
	case png.FormatError:
		return "FormatError: " + err.Error()
	case png.UnsupportedError:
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
	n := 0
	if p, ok := m.ColorModel().(color.Palette); ok {
		n = len(p)
	}
	return fmt.Sprintf("%v %08x %d", b, h.Sum32(), n)
}

func answer(data []byte) string {
	out := ""
	m, err := png.Decode(bytes.NewReader(data))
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

// goPNGAnswer is the coproc's answer in Go.
func goPNGAnswer(data []byte) string {
	errText := func(err error) string {
		if err == nil {
			return "<nil>"
		}
		switch err.(type) {
		case png.FormatError:
			return "FormatError: " + err.Error()
		case png.UnsupportedError:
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
		n := 0
		if p, ok := m.ColorModel().(color.Palette); ok {
			n = len(p)
		}
		return fmt.Sprintf("%v %08x %d", b, h.Sum32(), n)
	}
	out := ""
	m, err := png.Decode(bytes.NewReader(data))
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

// FuzzPNG: image/png decodes arbitrary bytes, through png.Decode and
// image.DecodeConfig, to Go's image (bounds, a CRC of every pixel's
// color, the palette's length) or error (M82 T3). Inputs whose header
// declares more than 2^18 pixels are skipped (both would allocate them).
// Run with go test ./internal/driver -run '^$' -fuzz FuzzPNG.
func FuzzPNG(f *testing.F) {
	for _, s := range pngFuzzSeeds() {
		f.Add(s)
	}
	c := startCoproc(f, "png", pngFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			return
		}
		if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width*cfg.Height > 1<<18 {
			return
		}
		got := c.ask(t, hex.EncodeToString(data))
		if want := goPNGAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// pngFuzzSeeds are small PNGs of several color types, interlaced and
// not, made by Go's encoder.
func pngFuzzSeeds() [][]byte {
	var out [][]byte
	add := func(m image.Image) {
		var b bytes.Buffer
		if err := png.Encode(&b, m); err == nil {
			out = append(out, b.Bytes())
		}
	}
	g := image.NewGray(image.Rect(0, 0, 5, 3))
	for i := range g.Pix {
		g.Pix[i] = uint8(i * 17)
	}
	add(g)
	n := image.NewNRGBA(image.Rect(0, 0, 3, 4))
	for i := range n.Pix {
		n.Pix[i] = uint8(i * 29)
	}
	add(n)
	p := image.NewPaletted(image.Rect(0, 0, 6, 2), color.Palette{color.Black, color.NRGBA{200, 10, 10, 128}, color.White})
	for i := range p.Pix {
		p.Pix[i] = uint8(i % 3)
	}
	add(p)
	add(image.NewGray16(image.Rect(0, 0, 2, 2)))
	out = append(out, []byte{}, []byte("\x89PNG\r\n\x1a\n"))
	dir := filepath.Join(runtime.GOROOT(), "src", "image", "png", "testdata")
	for _, name := range []string{"gray-gradient.interlaced.png", "pngsuite/basn3p08-trns.png", "pngsuite/basn0g16.png", "pngsuite/basn3p04-31i.png", "pngsuite/ftbbn0g01.png", "invalid-zlib.png"} {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil && len(b) <= 4096 {
			out = append(out, b)
		}
	}
	return out
}
