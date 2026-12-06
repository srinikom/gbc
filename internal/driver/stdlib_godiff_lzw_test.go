package driver_test

import (
	"bytes"
	"compress/lzw"
	"encoding/hex"
	"fmt"
	"io"
	"testing"
)

// TestStdDifferentialLZW: compress/lzw (M71 T1), lowered from Go's
// source. Every order and literal width over empty, short, repetitive,
// random and text inputs written in pseudo-random chunks: the
// compressed bytes and the number of writes on the underlying writer
// equal Go's, and the stream decodes; truncated and corrupt streams,
// wrong order or width, unknown order, out-of-range width, input bytes
// too large for the width, a failing writer, writes and reads after
// Close, Reset through the concrete types, a source that is not an
// io.ByteReader.
func TestStdDifferentialLZW(t *testing.T) {
	goDiffRun(t, lzwProg)
}

const lzwProg = `package main

import (
	"bytes"
	"compress/lzw"
	"errors"
	"fmt"
	"io"
	"strings"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

// chanWriter sends a copy of each write on a channel.
type chanWriter struct {
	ch chan []byte
}

func (c *chanWriter) Write(p []byte) (int, error) {
	b := make([]byte, len(p))
	copy(b, p)
	c.ch <- b
	return len(p), nil
}

// failWriter fails after n bytes.
type failWriter struct {
	n int
}

func (f *failWriter) Write(p []byte) (int, error) {
	if len(p) > f.n {
		return 0, errors.New("disk full")
	}
	return len(p), nil
}

func compress(data []byte, order lzw.Order, width int) ([]byte, int) {
	ch := make(chan []byte, 10000)
	w := lzw.NewWriter(&chanWriter{ch: ch}, order, width)
	var r rng
	r.s = uint64(len(data)) + 7
	for off := 0; off < len(data); {
		n := int(r.next()%3000) + 1
		if n > len(data)-off {
			n = len(data) - off
		}
		if _, err := w.Write(data[off : off+n]); err != nil {
			fmt.Println("write error:", err)
			break
		}
		off += n
	}
	if err := w.Close(); err != nil {
		fmt.Println("close error:", err)
	}
	if err := w.Close(); err != nil {
		fmt.Println("second close error:", err)
	}
	_, err := w.Write([]byte{1})
	fmt.Println("write after close:", err)
	close(ch)
	var out []byte
	writes := 0
	for b := range ch {
		out = append(out, b...)
		writes++
	}
	return out, writes
}

func decompress(comp []byte, order lzw.Order, width int) {
	r := lzw.NewReader(bytes.NewReader(comp), order, width)
	got, err := io.ReadAll(r)
	fmt.Printf("  decoded %d bytes err=%v sum=%d\n", len(got), err, sum(got))
	n, err := r.Read(make([]byte, 10))
	fmt.Println("  read again:", n, err)
	r.Close()
	n, err = r.Read(make([]byte, 10))
	fmt.Println("  read after close:", n, err)
}

func sum(b []byte) int {
	s := 0
	for i, c := range b {
		s = (s*31 + int(c) + i) % 1000000007
	}
	return s
}

func main() {
	var r rng
	r.s = 12345
	var inputs [][]byte
	inputs = append(inputs, nil, []byte("a"), []byte("TOBEORNOTTOBEORTOBEORNOT"))
	inputs = append(inputs, []byte(strings.Repeat("abcabcabd", 3000)))
	rnd := make([]byte, 70000)
	for i := range rnd {
		rnd[i] = byte(r.next())
	}
	inputs = append(inputs, rnd)
	txt := make([]byte, 50000)
	for i := range txt {
		txt[i] = "etaoin shrdlu"[r.next()%13]
	}
	inputs = append(inputs, txt)
	for _, order := range []lzw.Order{lzw.LSB, lzw.MSB} {
		for width := 2; width <= 8; width++ {
			for i, in := range inputs {
				data := make([]byte, len(in))
				mask := byte(1<<width - 1)
				for j, c := range in {
					data[j] = c & mask
				}
				comp, writes := compress(data, order, width)
				fmt.Printf("order=%d width=%d input=%d len=%d comp=%d writes=%d head=%x sum=%d\n", order, width, i, len(data), len(comp), writes, head(comp), sum(comp))
				decompress(comp, order, width)
			}
		}
	}
	// errors
	comp, _ := compress([]byte("hello hello hello"), lzw.LSB, 8)
	for cut := 0; cut < len(comp); cut += 3 {
		decompress(comp[:cut], lzw.LSB, 8)
	}
	bad := append([]byte{}, comp...)
	bad[2] ^= 0xff
	decompress(bad, lzw.LSB, 8)
	decompress(comp, lzw.LSB, 7)
	decompress(comp, lzw.MSB, 8)
	decompress(comp, lzw.Order(5), 8)
	decompress(comp, lzw.LSB, 9)
	decompress([]byte{0xff, 0xff, 0xff, 0xff}, lzw.LSB, 8)
	// out of range input byte
	cw, _ := compress([]byte{1, 2, 200}, lzw.LSB, 4)
	fmt.Printf("width4 overflow: %x\n", cw)
	// writer errors
	ww := lzw.NewWriter(&failWriter{n: 100}, lzw.LSB, 8)
	big := make([]byte, 20000)
	for i := range big {
		big[i] = byte(r.next())
	}
	_, err := ww.Write(big)
	fmt.Println("fail write:", err)
	_, err = ww.Write(big)
	fmt.Println("fail write again:", err)
	fmt.Println("fail close:", ww.Close())
	ww2 := lzw.NewWriter(&chanWriter{ch: make(chan []byte, 1)}, lzw.Order(3), 8)
	_, err = ww2.Write([]byte("x"))
	fmt.Println("bad order write:", err)
	fmt.Println("bad order close:", ww2.Close())
	ww3 := lzw.NewWriter(&chanWriter{ch: make(chan []byte, 1)}, lzw.LSB, 1)
	_, err = ww3.Write([]byte("x"))
	fmt.Println("bad width write:", err)
	// Reset through the concrete types
	rr := lzw.NewReader(strings.NewReader(""), lzw.LSB, 8)
	rr.(*lzw.Reader).Reset(bytes.NewReader(comp), lzw.LSB, 8)
	got, err := io.ReadAll(rr)
	fmt.Printf("reset reader: %q %v\n", got, err)
	ch := make(chan []byte, 100)
	wr := lzw.NewWriter(&chanWriter{ch: make(chan []byte, 1)}, lzw.LSB, 8)
	wr.(*lzw.Writer).Reset(&chanWriter{ch: ch}, lzw.MSB, 8)
	wr.Write([]byte("reset writer reset writer"))
	wr.Close()
	close(ch)
	var all []byte
	for b := range ch {
		all = append(all, b...)
	}
	fmt.Printf("reset writer: %x\n", all)
	// a non-ByteReader source read in blocks
	type onlyReader struct{ io.Reader }
	got, err = io.ReadAll(lzw.NewReader(onlyReader{bytes.NewReader(comp)}, lzw.LSB, 8))
	fmt.Printf("block source: %q %v\n", got, err)
}

func head(b []byte) []byte {
	if len(b) > 16 {
		return b[:16]
	}
	return b
}
`

const lzwFuzzProg = `package main

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil || len(data) < 1 {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		order := lzw.Order(data[0] & 1)
		width := int(data[0]>>1)%7 + 2
		r := lzw.NewReader(bytes.NewReader(data[1:]), order, width)
		out, err := io.ReadAll(r)
		fmt.Printf("%x %v\n", out, err)
		fmt.Println(".")
	}
}
`

func goLZWAnswer(data []byte) string {
	order := lzw.Order(data[0] & 1)
	width := int(data[0]>>1)%7 + 2
	r := lzw.NewReader(bytes.NewReader(data[1:]), order, width)
	out, err := io.ReadAll(r)
	return fmt.Sprintf("%x %v\n", out, err)
}

// FuzzLZW: compress/lzw decodes arbitrary bytes (the first byte picks
// the order and literal width) to Go's output and error (M71 T1). Run
// with go test ./internal/driver -run '^$' -fuzz FuzzLZW.
func FuzzLZW(f *testing.F) {
	for _, s := range []string{"\x00", "\x0e\x00\x01", "\x0f\xff\xff\xff\xff"} {
		f.Add([]byte(s))
	}
	for _, in := range []string{"TOBEORNOTTOBEORTOBEORNOT#", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		for _, order := range []lzw.Order{lzw.LSB, lzw.MSB} {
			var buf bytes.Buffer
			w := lzw.NewWriter(&buf, order, 8)
			w.Write([]byte(in))
			w.Close()
			f.Add(append([]byte{byte(6<<1) | byte(order)}, buf.Bytes()...))
		}
	}
	c := startCoproc(f, "lzw", lzwFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 1 {
			return
		}
		got := c.ask(t, hex.EncodeToString(data))
		if want := goLZWAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}
