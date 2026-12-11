package driver_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"path/filepath"
	"runtime"
	"testing"
)

// TestStdDifferentialGIF: image/gif (M82 T5), lowered from Go's source.
// Go's image/testdata GIFs (global palette, interlaced, 5 bpp, gray,
// local palettes) decoded through gif.Decode, gif.DecodeAll,
// gif.DecodeConfig, image.Decode and image.DecodeConfig (bounds, the
// palette's length and a CRC of its colors, a CRC of Pix, stride, delays,
// disposals, loop count, background index); truncated copies at 23
// lengths and copies with one corrupted byte at 23 offsets of each
// (errors by text); GBC-built animations (several frames, delays,
// disposal methods, loop counts -1, 0 and 3, a global palette with
// frames using it, copies of it and local palettes, transparent entries,
// frames not at the origin, a stride wider than the frame) encoded with
// EncodeAll byte for byte (length and CRC) and decoded back; Encode of
// non-paletted images (FloydSteinberg, NumColors 1 to 256, a Quantizer, a
// Drawer, an image with a palette color model, a Paletted image with too
// many colors, bounds not at the origin); encoder errors (no images,
// mismatched delays and disposals, empty palette, out of bounds, too
// large, a non-palette color model, pixels outside the palette) and a
// writer failing after n bytes; a reader without ReadByte; an empty
// input: output equal to go run's.
func TestStdDifferentialGIF(t *testing.T) {
	goDiffRun(t, gifProg, filepath.Join(runtime.GOROOT(), "src", "image", "testdata"))
}

const gifProg = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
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

//gbc:param err=ref
func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return "error: " + err.Error()
}

// pal describes a palette.
func pal(p color.Palette) string {
	h := crc32.NewIEEE()
	for _, c := range p {
		r, g, b, a := c.RGBA()
		h.Write([]byte{byte(r >> 8), byte(r), byte(g >> 8), byte(g), byte(b >> 8), byte(b), byte(a >> 8), byte(a)})
	}
	return fmt.Sprintf("palette[%d] %08x", len(p), h.Sum32())
}

func model(cm color.Model) string {
	if cm == nil {
		return "nil model"
	}
	if p, ok := cm.(color.Palette); ok {
		return pal(p)
	}
	return "other model"
}

func frame(m *image.Paletted) string {
	return fmt.Sprintf("%v %s pix=%08x/%d/%d", m.Bounds(), pal(m.Palette), crc32.ChecksumIEEE(m.Pix), len(m.Pix), m.Stride)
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
	s := fmt.Sprintf("%v colors=%08x", b, h.Sum32())
	if p, ok := m.(*image.Paletted); ok {
		s += " " + frame(p)
	}
	return s
}

func decodeAll(name string, data []byte, full bool) {
	m, err := gif.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: Decode: %s\n", name, errText(err))
	} else {
		fmt.Printf("%s: Decode: %s\n", name, summary(m))
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: DecodeAll: %s\n", name, errText(err))
	} else {
		fmt.Printf("%s: DecodeAll: %d frames loop=%d delay=%v disposal=%v bg=%d %dx%d %s\n", name, len(g.Image), g.LoopCount, g.Delay, g.Disposal, g.BackgroundIndex, g.Config.Width, g.Config.Height, model(g.Config.ColorModel))
		for i, f := range g.Image {
			fmt.Printf("  %d: %s\n", i, frame(f))
		}
	}
	if !full {
		return
	}
	c, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		fmt.Printf("%s: DecodeConfig: %s\n", name, errText(err))
	} else {
		fmt.Printf("%s: DecodeConfig: %dx%d %s\n", name, c.Width, c.Height, model(c.ColorModel))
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

// plainReader is a reader without ReadByte (gif adds its own buffering).
type plainReader struct {
	mu   sync.Mutex
	data []byte
	n    int
}

func (r *plainReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n >= len(r.data) {
		return 0, errors.New("plain reader: no more data")
	}
	k := copy(p, r.data[r.n:min(len(r.data), r.n+7)])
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

// grayQuantizer is a draw.Quantizer returning gray levels.
type grayQuantizer struct{}

func (grayQuantizer) Quantize(p color.Palette, m image.Image) color.Palette {
	n := cap(p) - len(p)
	for i := 0; i < n; i++ {
		v := uint8(i * 255 / max(1, n-1))
		p = append(p, color.Gray{v})
	}
	return p
}

func randPalette(r *rng, n int, transparent int) color.Palette {
	p := make(color.Palette, n)
	for i := range p {
		v := r.next()
		p[i] = color.RGBA{uint8(v), uint8(v >> 8), uint8(v >> 16), 0xff}
	}
	if transparent >= 0 && transparent < n {
		p[transparent] = color.RGBA{}
	}
	return p
}

// copyPal copies p[:n].
func copyPal(p color.Palette, n int) color.Palette {
	var q color.Palette
	for _, c := range p[:n] {
		q = append(q, c)
	}
	return q
}

func randFrame(r *rng, rect image.Rectangle, p color.Palette) *image.Paletted {
	n := len(p)
	m := image.NewPaletted(rect, p)
	for i := range m.Pix {
		m.Pix[i] = uint8(int(r.next()>>3) % n)
	}
	// runs, so LZW finds repeats
	for i := 1; i < len(m.Pix); i++ {
		if r.next()&3 != 0 {
			m.Pix[i] = m.Pix[i-1]
		}
	}
	return m
}

func encodeAll(name string, g *gif.GIF) {
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, g)
	fmt.Printf("%s: EncodeAll: %s %d %08x\n", name, errText(err), buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))
	if err == nil {
		decodeAll(name+" back", buf.Bytes(), false)
	}
}

func rgbaImage(r *rng, rect image.Rectangle) *image.RGBA {
	m := image.NewRGBA(rect)
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			v := r.next()
			m.Set(x, y, color.RGBA{uint8(x * 9), uint8(y * 13), uint8(v), 0xff})
		}
	}
	return m
}

// (o is owned: callers pass nil)
//
//gbc:param o=own
func encode(name string, m image.Image, o *gif.Options) {
	var buf bytes.Buffer
	err := gif.Encode(&buf, m, o)
	fmt.Printf("%s: Encode: %s %d %08x\n", name, errText(err), buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))
	if err == nil {
		decodeAll(name+" back", buf.Bytes(), false)
	}
}

func main() {
	dir := os.Args[1]
	files, _ := filepath.Glob(filepath.Join(dir, "*.gif"))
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
			off := (len(data) * i / 23) ^ 5
			if off >= len(data) {
				continue
			}
			c := make([]byte, len(data))
			copy(c, data)
			c[off] ^= 0x5a
			decodeAll(fmt.Sprintf("%s^%d", name, off), c, false)
		}
		decodeAll(name+" plain", data, false)
		//gbc:clone
		m, err := gif.Decode(&plainReader{data: data})
		if err != nil {
			fmt.Printf("%s plain reader: %s\n", name, errText(err))
		} else {
			fmt.Printf("%s plain reader: %s\n", name, summary(m))
		}
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err == nil {
			encodeAll(name+" re-encoded", g)
		}
		if strings.Contains(name, "video-001.gif") {
			for _, n := range []int{0, 30, 200, 900} {
				w := &failWriter{n: n}
				err := gif.EncodeAll(w, g)
				fmt.Printf("%s failing writer %d: %s\n", name, n, errText(err))
			}
		}
	}
	decodeAll("empty", []byte{}, true)
	decodeAll("not gif", []byte("GIF87b and more"), true)

	r := &rng{12345}
	// animations
	for _, loop := range []int{-1, 0, 3} {
		global := randPalette(r, 16, -1)
		g := &gif.GIF{LoopCount: loop, BackgroundIndex: 2}
		for i := 0; i < 5; i++ {
			var p color.Palette
			switch i % 4 {
			case 0:
				p = copyPal(global, len(global)) // a copy of the global palette
			case 1:
				p = randPalette(r, 7+i*20, -1) // a local palette
			case 2:
				p = randPalette(r, 4, 1) // transparency
			case 3:
				p = copyPal(global, 9) // a prefix of the global palette
			}
			rect := image.Rect(i, 2*i, 40-i*3, 30-i)
			g.Image = append(g.Image, randFrame(r, rect, p))
			g.Delay = append(g.Delay, i*7)
			g.Disposal = append(g.Disposal, byte(i%4))
		}
		g.Config = image.Config{ColorModel: global, Width: 40, Height: 30}
		encodeAll(fmt.Sprintf("anim loop=%d", loop), g)
	}
	// frames without a global palette and without disposals
	{
		g := &gif.GIF{}
		for i := 0; i < 3; i++ {
			pp1 := randPalette(r, 2<<i, i-1)
			g.Image = append(g.Image, randFrame(r, image.Rect(0, 0, 11-i, 5), pp1))
			g.Delay = append(g.Delay, 0)
		}
		encodeAll("no global", g)
		// a frame with a stride wider than the frame: draw into a frame of
		// a bigger backing store
		pp2 := randPalette(r, 8, -1)
		big := randFrame(r, image.Rect(0, 0, 20, 8), pp2)
		big.Stride = 25
		big.Pix = append(big.Pix, make([]uint8, 5*8)...)
		g2 := &gif.GIF{Image: []*image.Paletted{big}, Delay: []int{3}, LoopCount: 2}
		encodeAll("wide stride", g2)
	}
	// errors
	encodeAll("no images", &gif.GIF{})
	pp3 := randPalette(r, 4, -1)
	encodeAll("mismatched delays", &gif.GIF{Image: []*image.Paletted{randFrame(r, image.Rect(0, 0, 3, 3), pp3)}})
	pp4 := randPalette(r, 4, -1)
	encodeAll("mismatched disposal", &gif.GIF{Image: []*image.Paletted{randFrame(r, image.Rect(0, 0, 3, 3), pp4)}, Delay: []int{0}, Disposal: []byte{0, 1}})
	pp5 := randPalette(r, 4, -1)
	encodeAll("not a palette", &gif.GIF{Image: []*image.Paletted{randFrame(r, image.Rect(0, 0, 3, 3), pp5)}, Delay: []int{0}, Config: image.Config{ColorModel: color.RGBAModel, Width: 3, Height: 3}})
	pp6 := randPalette(r, 4, -1)
	pp6b := randPalette(r, 4, -1)
	encodeAll("out of bounds", &gif.GIF{Image: []*image.Paletted{randFrame(r, image.Rect(0, 0, 5, 3), pp6)}, Delay: []int{0}, Config: image.Config{ColorModel: pp6b, Width: 3, Height: 3}})
	encodeAll("empty palette", &gif.GIF{Image: []*image.Paletted{image.NewPaletted(image.Rect(0, 0, 3, 3), color.Palette{})}, Delay: []int{0}})
	pp7 := randPalette(r, 300, -1)
	encodeAll("too many colors", &gif.GIF{Image: []*image.Paletted{randFrame(r, image.Rect(0, 0, 3, 3), pp7)}, Delay: []int{0}})
	pp8 := randPalette(r, 4, -1)
	pp9 := randPalette(r, 257, -1)
	encodeAll("global too many colors", &gif.GIF{Image: []*image.Paletted{randFrame(r, image.Rect(0, 0, 3, 3), pp8)}, Delay: []int{0}, Config: image.Config{ColorModel: pp9, Width: 3, Height: 3}})
	{
		pp10 := randPalette(r, 4, -1)
		bad := randFrame(r, image.Rect(0, 0, 4, 4), pp10)
		bad.Pix[5] = 200
		encodeAll("pixel outside palette", &gif.GIF{Image: []*image.Paletted{bad}, Delay: []int{0}})
	}
	encode("too large", image.NewRGBA(image.Rect(0, 0, 1<<16, 1)), nil)

	// Encode
	src := rgbaImage(r, image.Rect(0, 0, 37, 23))
	encode("rgba", src, nil)
	for _, n := range []int{1, 2, 16, 100, 256, 300, -1} {
		encode(fmt.Sprintf("rgba NumColors=%d", n), src, &gif.Options{NumColors: n})
	}
	encode("rgba quantizer", src, &gif.Options{NumColors: 8, Quantizer: grayQuantizer{}})
	encode("rgba drawer", src, &gif.Options{NumColors: 64, Drawer: draw.Src})
	encode("rgba offset", rgbaImage(r, image.Rect(5, 7, 30, 19)), nil)
	gray := image.NewGray(image.Rect(0, 0, 16, 16))
	for i := range gray.Pix {
		gray.Pix[i] = uint8(i)
	}
	encode("gray", gray, nil)
	pp11 := randPalette(r, 40, 3)
	pm := randFrame(r, image.Rect(3, 4, 20, 14), pp11)
	encode("paletted", pm, nil)
	encode("paletted NumColors=16", pm, &gif.Options{NumColors: 16})
	encode("plan9", randFrame(r, image.Rect(0, 0, 30, 20), palette.Plan9), nil)
	encode("websafe", randFrame(r, image.Rect(0, 0, 30, 20), palette.WebSafe), nil)
	fmt.Println("done")
}
`

// gifFuzzProg answers decode queries (hex input lines) with gif's results.
const gifFuzzProg = `package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/gif"
	"os"
)

func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return "error: " + err.Error()
}

func answer(data []byte) string {
	out := ""
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		out += "decode " + errText(err) + "\n"
	} else {
		out += fmt.Sprintf("decode %d %d %v %v\n", len(g.Image), g.LoopCount, g.Delay, g.Disposal)
		for _, m := range g.Image {
			out += fmt.Sprintf("%v %d %08x\n", m.Bounds(), len(m.Palette), crc32.ChecksumIEEE(m.Pix))
		}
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

// goGIFAnswer is the coproc's answer in Go.
func goGIFAnswer(data []byte) string {
	errText := func(err error) string {
		if err == nil {
			return "<nil>"
		}
		return "error: " + err.Error()
	}
	out := ""
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		out += "decode " + errText(err) + "\n"
	} else {
		out += fmt.Sprintf("decode %d %d %v %v\n", len(g.Image), g.LoopCount, g.Delay, g.Disposal)
		for _, m := range g.Image {
			out += fmt.Sprintf("%v %d %08x\n", m.Bounds(), len(m.Palette), crc32.ChecksumIEEE(m.Pix))
		}
	}
	c, f, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		out += "config " + f + " " + errText(err) + "\n"
	} else {
		out += fmt.Sprintf("config %s %dx%d\n", f, c.Width, c.Height)
	}
	return out
}

// FuzzGIF: image/gif decodes arbitrary bytes, through gif.DecodeAll and
// image.DecodeConfig, to Go's frames (bounds, palette length, a CRC of
// Pix, delays, disposals, loop count) or error (M82 T5). Inputs whose
// screen is larger than 2^18 pixels are skipped (both would allocate
// frames that large).
// Run with go test ./internal/driver -run '^$' -fuzz FuzzGIF.
func FuzzGIF(f *testing.F) {
	for _, s := range gifFuzzSeeds() {
		f.Add(s)
	}
	c := startCoproc(f, "gif", gifFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			return
		}
		if cfg, err := gif.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width*cfg.Height > 1<<18 {
			return
		}
		got := c.ask(t, hex.EncodeToString(data))
		if want := goGIFAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// gifFuzzSeeds are small GIFs made by Go's encoder: one frame, an
// animation with local palettes and transparency, an interlaced-flag
// copy.
func gifFuzzSeeds() [][]byte {
	var out [][]byte
	r := uint32(7)
	next := func() uint32 {
		r ^= r << 13
		r ^= r >> 17
		r ^= r << 5
		return r
	}
	frame := func(rect image.Rectangle, p color.Palette) *image.Paletted {
		m := image.NewPaletted(rect, p)
		for i := range m.Pix {
			m.Pix[i] = uint8(int(next()) % len(p))
		}
		return m
	}
	g := &gif.GIF{Image: []*image.Paletted{frame(image.Rect(0, 0, 8, 6), palette.Plan9[:16])}, Delay: []int{0}}
	var buf bytes.Buffer
	gif.EncodeAll(&buf, g)
	out = append(out, append([]byte(nil), buf.Bytes()...))
	g = &gif.GIF{LoopCount: 2, Config: image.Config{ColorModel: color.Palette(palette.Plan9[:4]), Width: 10, Height: 10}}
	for i := 0; i < 3; i++ {
		p := color.Palette{color.RGBA{1, 2, 3, 255}, color.RGBA{}, color.RGBA{200, 0, 0, 255}}
		g.Image = append(g.Image, frame(image.Rect(i, i, 10-i, 9), p))
		g.Delay = append(g.Delay, i)
		g.Disposal = append(g.Disposal, byte(i))
	}
	buf.Reset()
	gif.EncodeAll(&buf, g)
	out = append(out, append([]byte(nil), buf.Bytes()...))
	return out
}
