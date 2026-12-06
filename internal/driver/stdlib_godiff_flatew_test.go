package driver_test

import "testing"

// TestStdDifferentialFlateWriter: compress/flate's Writer (M71 T4,
// hand-ported compressor in compress/internal/flatecore) at levels
// -2..9 over a deterministic corpus (empty, short, text around the
// 64 KiB block limit, random, runs, skewed, mixed, zeros) written whole
// or in chunks, with a Flush point and a dictionary: the compressed
// bytes (printed in full or as length and checksum) equal Go's and
// decode back through flate's reader; invalid levels, repeated flushes,
// Reset with and without a dictionary, a failing writer, use after
// Close, io.Copy into a Writer.
func TestStdDifferentialFlateWriter(t *testing.T) {
	goDiffRun(t, flateWriterProg)
}

const flateWriterProg = `package main

import (
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"io"
	"sync"
)

func sum(b []byte) int {
	s := 0
	for i, c := range b {
		s = (s*31 + int(c) + i) % 1000000007
	}
	return s
}

// rng is a deterministic generator (xorshift).
type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func corpus() [][]byte {
	r := &rng{s: 88172645463325252}
	random := make([]byte, 150000)
	for i := range random {
		random[i] = byte(r.next())
	}
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "deflate ", "huffman ", "\n"}
	var text []byte
	for len(text) < 200000 {
		text = append(text, words[r.next()%uint64(len(words))]...)
	}
	runs := make([]byte, 0, 100000)
	for len(runs) < 100000 {
		c := byte(r.next() % 4)
		n := int(r.next()%300) + 1
		for i := 0; i < n; i++ {
			runs = append(runs, 'a'+c)
		}
	}
	skewed := make([]byte, 70000)
	for i := range skewed {
		v := r.next() % 100
		switch {
		case v < 60:
			skewed[i] = 'e'
		case v < 90:
			skewed[i] = byte('a' + v%7)
		default:
			skewed[i] = byte(v)
		}
	}
	mixed := append(append(append([]byte{}, text[:40000]...), random[:30000]...), make([]byte, 50000)...)
	return [][]byte{
		nil,
		[]byte("a"),
		[]byte("hello, hello, hello world"),
		append([]byte{}, text[:65535]...),
		append([]byte{}, text[:65536]...),
		append([]byte{}, text[:65537]...),
		text,
		append([]byte{}, random[:16]...),
		append([]byte{}, random[:200]...),
		append([]byte{}, random[:65535]...),
		random,
		runs,
		skewed,
		mixed,
		make([]byte, 140000),
	}
}

// failWriter fails after n bytes.
type failWriter struct {
	mu sync.Mutex
	n  int
}

func (f *failWriter) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(p) > f.n {
		k := f.n
		f.n = 0
		return k, errors.New("disk full")
	}
	f.n -= len(p)
	return len(p), nil
}

func compress(level int, useDict bool, dict []byte, in []byte, chunk, flushAt int) []byte {
	var buf bytes.Buffer
	var zw *flate.Writer
	var err error
	if useDict {
		zw, err = flate.NewWriterDict(&buf, level, dict)
	} else {
		zw, err = flate.NewWriter(&buf, level)
	}
	if err != nil {
		fmt.Println("  new:", err)
		return nil
	}
	written := 0
	for i := 0; i < len(in); i += chunk {
		end := i + chunk
		if end > len(in) {
			end = len(in)
		}
		n, err := zw.Write(in[i:end])
		written += n
		if err != nil {
			fmt.Println("  write:", err)
		}
		if flushAt > 0 && i/chunk == flushAt {
			if err := zw.Flush(); err != nil {
				fmt.Println("  flush:", err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		fmt.Println("  close:", err)
	}
	if err := zw.Close(); err != nil {
		fmt.Println("  close again:", err)
	}
	if written != len(in) {
		fmt.Println("  written", written)
	}
	return buf.Bytes()
}

func decompress(comp []byte, useDict bool, dict []byte) ([]byte, error) {
	var r io.ReadCloser
	if useDict {
		r = flate.NewReaderDict(bytes.NewReader(comp), dict)
	} else {
		r = flate.NewReader(bytes.NewReader(comp))
	}
	out, err := io.ReadAll(r)
	r.Close()
	return out, err
}

func main() {
	inputs := corpus()
	dict := []byte("the quick brown fox jumps over the lazy dog deflate huffman")
	for level := -2; level <= 9; level++ {
		for ii, in := range inputs {
			chunks := []int{1 << 30, 4096}
			if len(in) < 70000 {
				chunks = append(chunks, 1000)
			}
			for _, chunk := range chunks {
				for _, useDict := range []bool{false, true} {
					if useDict && chunk != 4096 {
						continue
					}
					flushAt := 0
					if chunk == 4096 {
						flushAt = 3
					}
					comp := compress(level, useDict, dict, in, chunk, flushAt)
					out, err := decompress(comp, useDict, dict)
					if !bytes.Equal(out, in) {
						fmt.Println("  round trip differs:", err)
					}
					if len(comp) <= 64 {
						fmt.Printf("level=%d in=%d chunk=%d dict=%v len=%d %x\n", level, ii, chunk, useDict, len(comp), comp)
					} else {
						fmt.Printf("level=%d in=%d chunk=%d dict=%v len=%d sum=%d\n", level, ii, chunk, useDict, len(comp), sum(comp))
					}
				}
			}
		}
	}
	// invalid levels
	for _, level := range []int{-3, 10, 100} {
		var buf bytes.Buffer
		_, err := flate.NewWriter(&buf, level)
		fmt.Println("level", level, err)
	}
	// Flush with nothing pending, several times
	var buf bytes.Buffer
	zw, _ := flate.NewWriter(&buf, 6)
	zw.Flush()
	zw.Flush()
	zw.Write([]byte("abc"))
	zw.Flush()
	zw.Close()
	fmt.Printf("flushes %x\n", buf.Bytes())
	// Reset to a new buffer, with and without a dictionary
	for _, useDict := range []bool{false, true} {
		var b1, b2 bytes.Buffer
		var w *flate.Writer
		if useDict {
			w, _ = flate.NewWriterDict(&b1, 5, dict)
		} else {
			w, _ = flate.NewWriter(&b1, 5)
		}
		w.Write(inputs[3])
		w.Close()
		w.Reset(&b2)
		w.Write(inputs[3])
		w.Close()
		fmt.Println("reset", len(b1.Bytes()), sum(b1.Bytes()), len(b2.Bytes()), sum(b2.Bytes()), bytes.Equal(b1.Bytes(), b2.Bytes()))
	}
	// a failing writer
	for _, limit := range []int{0, 10, 1000, 30000} {
		for _, level := range []int{0, 1, 6, -2} {
			fw := &failWriter{n: limit}
			w, _ := flate.NewWriter(fw, level)
			var errs []string
			for i := 0; i < 20; i++ {
				_, err := w.Write(inputs[6][i*5000 : (i+1)*5000])
				if err != nil {
					errs = append(errs, "w:"+err.Error())
				}
			}
			if err := w.Flush(); err != nil {
				errs = append(errs, "f:"+err.Error())
			}
			if err := w.Close(); err != nil {
				errs = append(errs, "c:"+err.Error())
			}
			n, err := w.Write([]byte("x"))
			fmt.Println("fail", limit, level, len(errs), n, err)
			if len(errs) > 0 {
				fmt.Println("  first", errs[0])
			}
		}
	}
	// writes after Close
	var cb bytes.Buffer
	cw, _ := flate.NewWriter(&cb, 6)
	cw.Write([]byte("hello"))
	fmt.Println("close", cw.Close())
	n, err := cw.Write([]byte("more"))
	fmt.Println("after close", n, err, cw.Flush(), cw.Close())
	fmt.Printf("%x\n", cb.Bytes())
	// Go decodes GBC's streams and GBC decodes Go's: the differential
	// test compares the printed bytes; here a round trip through a
	// Writer used as an io.Writer
	var ib bytes.Buffer
	iw, _ := flate.NewWriter(&ib, 9)
	io.Copy(iw, bytes.NewReader(inputs[12]))
	iw.Close()
	out, err := decompress(ib.Bytes(), false, dict)
	fmt.Println("io.Copy", len(ib.Bytes()), sum(ib.Bytes()), bytes.Equal(out, inputs[12]), err)
}
`
