// Command compress measures compress/flate and compress/gzip throughput
// (M71 T8): flate levels 1, 6 and 9, compressing and decompressing an
// 8 MiB text corpus, and a gzip round trip. Build it with
// `gbc build -release` and `go build` and compare (docs/performance.md);
// the compressed sizes and checksums printed first must match.
package main

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"time"
)

// corpus is deterministic text: words from a small vocabulary picked by
// a linear congruential generator, so it compresses about as well as
// English prose.
func corpus(n int) []byte {
	words := []string{"the", "quick", "brown", "fox", "jumps", "over", "lazy", "dog",
		"compression", "archive", "stream", "borrow", "owner", "value", "lifetime",
		"goroutine", "channel", "buffer", "reader", "writer", "huffman", "deflate"}
	var b bytes.Buffer
	x := uint32(12345)
	for b.Len() < n {
		x = x*1664525 + 1013904223
		b.WriteString(words[int(x>>16)%len(words)])
		if x&0x1f == 0 {
			b.WriteString(".\n")
		} else {
			b.WriteByte(' ')
		}
	}
	return bytes.Clone(b.Bytes()[:n])
}

func compress(data []byte, level int) []byte {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, level)
	if err != nil {
		panic(err)
	}
	for off := 0; off < len(data); off += 32 << 10 {
		w.Write(data[off:min(off+32<<10, len(data))])
	}
	w.Close()
	return bytes.Clone(buf.Bytes())
}

// drain reads r to the end with a fixed buffer and returns the bytes
// read and their CRC-32.
func drain(r io.Reader) (int, uint32) {
	p := make([]byte, 32<<10)
	n := 0
	crc := uint32(0)
	for {
		k, err := r.Read(p)
		n += k
		crc = crc32.Update(crc, crc32.IEEETable, p[:k])
		if err == io.EOF {
			return n, crc
		}
		if err != nil {
			panic(err)
		}
	}
}

func decompress(comp []byte) (int, uint32) {
	var src io.Reader = bytes.NewReader(comp)
	r := flate.NewReader(src)
	n, crc := drain(r)
	r.Close()
	return n, crc
}

func gzipRoundTrip(data []byte) (int, int, uint32) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	w.Write(data)
	w.Close()
	size := buf.Len()
	var src io.Reader = bytes.NewReader(buf.Bytes())
	r, err := gzip.NewReader(src)
	if err != nil {
		panic(err)
	}
	n, crc := drain(r)
	return size, n, crc
}

func mbps(n int, d time.Duration) float64 {
	return float64(n) / (1 << 20) / d.Seconds()
}

func main() {
	data := corpus(8 << 20)
	fmt.Printf("corpus %d bytes crc %08x\n", len(data), crc32.ChecksumIEEE(data))
	var times []string
	for _, level := range []int{1, 6, 9} {
		t0 := time.Now()
		comp := compress(data, level)
		t1 := time.Now()
		n, crc := decompress(comp)
		t2 := time.Now()
		fmt.Printf("level %d: %d bytes, decompressed %d crc %08x\n", level, len(comp), n, crc)
		times = append(times, fmt.Sprintf("level %d: compress %.1f MB/s, decompress %.1f MB/s", level, mbps(len(data), t1.Sub(t0)), mbps(len(data), t2.Sub(t1))))
	}
	t0 := time.Now()
	size, n, crc := gzipRoundTrip(data)
	d := time.Since(t0)
	fmt.Printf("gzip: %d bytes, decompressed %d crc %08x\n", size, n, crc)
	times = append(times, fmt.Sprintf("gzip round trip: %.1f MB/s", mbps(len(data), d)))
	for _, s := range times {
		fmt.Fprintln(os.Stderr, s)
	}
}
