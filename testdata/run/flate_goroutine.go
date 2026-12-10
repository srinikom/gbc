// gocompat

// compress/flate used inside goroutines, at every level including
// BestSpeed: flatecore.newDeflateFast built its 128 KiB match table in
// a 393 KiB C stack frame, larger than a goroutine's 256 KiB stack, so
// a BestSpeed writer in a goroutine overflowed it. The table is now
// allocated.
package main

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"fmt"
	"io"
	"strings"
)

func roundTrip(level int, data string) string {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, level)
	if err != nil {
		return "writer: " + err.Error()
	}
	w.Write([]byte(data))
	w.Close()
	n := buf.Len()
	r := flate.NewReader(bytes.NewReader(buf.Bytes()))
	out, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		return "read: " + err.Error()
	}
	return fmt.Sprintf("level %d: %d bytes in, %d compressed, equal %v", level, len(data), n, string(out) == data)
}

func gzipRoundTrip(data string) string {
	var buf bytes.Buffer
	w, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	w.Write([]byte(data))
	w.Close()
	r, err := gzip.NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		return "gzip reader: " + err.Error()
	}
	out, _ := io.ReadAll(r)
	return fmt.Sprintf("gzip: equal %v", string(out) == data)
}

func main() {
	data := strings.Repeat("the quick brown fox jumps over the lazy dog. ", 2000)
	levels := []int{flate.NoCompression, flate.BestSpeed, flate.DefaultCompression, flate.BestCompression, flate.HuffmanOnly}
	results := make([]chan string, len(levels))
	for i, level := range levels {
		ch := make(chan string, 1)
		results[i] = ch
		go func(level int) {
			ch <- roundTrip(level, data)
		}(level)
	}
	for _, ch := range results {
		fmt.Println(<-ch)
	}
	done := make(chan string)
	go func() { done <- gzipRoundTrip(data) }()
	fmt.Println(<-done)
}
