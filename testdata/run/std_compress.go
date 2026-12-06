// gocompat
// compress/gzip, compress/zlib and compress/flate (M71); verified against
// Go by TestStdDifferentialGzip, Zlib and Flate. A gzip file with a
// header written to a buffer and read back, a zlib stream with a
// dictionary, flate at several levels, and a corrupted stream's error.
package main

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"fmt"
	"io"
	"strings"
	"time"
)

type logEntry struct {
	level string
	msg   string
}

func gzipLog(entries []logEntry) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Name = "app.log"
	zw.Comment = "rotated"
	zw.ModTime = time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)
	for _, e := range entries {
		fmt.Fprintf(zw, "%s: %s\n", e.level, e.msg)
	}
	if err := zw.Close(); err != nil {
		fmt.Println("close:", err)
	}
	return buf.Bytes()
}

func readAll(r io.Reader) (string, error) {
	var sb strings.Builder
	p := make([]byte, 64)
	for {
		n, err := r.Read(p)
		sb.Write(p[:n])
		if err == io.EOF {
			return sb.String(), nil
		}
		if err != nil {
			return sb.String(), err
		}
	}
}

func main() {
	entries := []logEntry{{"info", "started"}, {"warn", "disk 91% full"}, {"info", "stopped"}}
	data := gzipLog(entries)
	fmt.Printf("gzip: %d bytes, magic %x\n", len(data), data[:2])

	var src io.Reader = bytes.NewReader(data)
	zr, err := gzip.NewReader(src)
	if err != nil {
		fmt.Println("open:", err)
		return
	}
	fmt.Println("name:", zr.Name, "comment:", zr.Comment, "mtime:", zr.ModTime.UTC().Format(time.RFC3339))
	text, err := readAll(zr)
	fmt.Print(text)
	fmt.Println("err:", err)

	// zlib with a preset dictionary
	dict := []byte("hello world ")
	var zb bytes.Buffer
	zw, _ := zlib.NewWriterLevelDict(&zb, zlib.BestCompression, dict)
	zw.Write([]byte("hello world hello world hello gbc"))
	zw.Close()
	fmt.Printf("zlib: % x\n", zb.Bytes())
	var zsrc io.Reader = bytes.NewReader(zb.Bytes())
	r, err := zlib.NewReaderDict(zsrc, dict)
	if err != nil {
		fmt.Println("zlib open:", err)
		return
	}
	s, err := readAll(r)
	fmt.Printf("%q %v\n", s, err)
	r.Close()

	// flate levels
	input := []byte(strings.Repeat("abcabcabd", 200))
	for _, level := range []int{flate.NoCompression, flate.BestSpeed, flate.DefaultCompression, flate.HuffmanOnly} {
		var fb bytes.Buffer
		fw, _ := flate.NewWriter(&fb, level)
		fw.Write(input)
		fw.Close()
		var fsrc io.Reader = bytes.NewReader(fb.Bytes())
		fr := flate.NewReader(fsrc)
		out, err := readAll(fr)
		fmt.Println("flate level", level, fb.Len(), len(out) == len(input) && out == string(input), err)
	}

	// a corrupted gzip stream: the checksum fails
	bad := bytes.Clone(data)
	bad[len(bad)-8] ^= 0xff
	var bsrc io.Reader = bytes.NewReader(bad)
	br, err := gzip.NewReader(bsrc)
	if err != nil {
		fmt.Println("open:", err)
		return
	}
	_, err = readAll(br)
	fmt.Println("corrupt:", err, err == gzip.ErrChecksum)
}
