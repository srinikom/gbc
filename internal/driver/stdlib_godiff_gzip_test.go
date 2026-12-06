package driver_test

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"fmt"
	"io"
	"testing"
)

// TestStdDifferentialGzip: compress/gzip (M71 T5, over flatecore) at
// levels -2..9 over a deterministic corpus, whole and in chunks with a
// Flush: the bytes (header with name, comment, mtime and OS included)
// equal Go's and decode back; header variants (Latin-1 conversion,
// non-Latin-1 and NUL errors, empty and too large Extra, mtimes at and
// before the epoch); streams made by the gzip tool and Python, in reads
// of several sizes and from a source that is not an io.ByteReader; a
// hand-made FHCRC header, right and wrong; multistream on and off
// (Reset per member, EOF after the last), trailing junk, zeros and a
// partial magic; every truncation and a corrupted copy at each byte;
// Reader.Reset; Writer Flush before writing, Close twice, writes after
// Close, Reset, a failing writer, io.Copy both ways.
func TestStdDifferentialGzip(t *testing.T) {
	goDiffRun(t, gzipProg)
}

const gzipProg = `package main

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"sync"
	"time"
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
	random := make([]byte, 70000)
	for i := range random {
		random[i] = byte(r.next())
	}
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "gzip ", "member ", "\n"}
	var text []byte
	for len(text) < 100000 {
		text = append(text, words[r.next()%uint64(len(words))]...)
	}
	runs := make([]byte, 0, 50000)
	for len(runs) < 50000 {
		c := byte(r.next() % 4)
		n := int(r.next()%300) + 1
		for i := 0; i < n; i++ {
			runs = append(runs, 'a'+c)
		}
	}
	return [][]byte{
		nil,
		[]byte("a"),
		[]byte("hello, hello, hello world"),
		append([]byte{}, text[:65536]...),
		text,
		append([]byte{}, random[:300]...),
		random,
		runs,
	}
}

// onlyReader hides the io.ByteReader of its reader.
type onlyReader struct{ r *bytes.Reader }

func (o *onlyReader) Read(p []byte) (int, error) { return o.r.Read(p) }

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

func describe(err error) string {
	if err == nil {
		return "<nil>"
	}
	if e, ok := err.(flate.CorruptInputError); ok {
		return fmt.Sprintf("CorruptInputError(%d)", int64(e))
	}
	if err == io.EOF {
		return "EOF"
	}
	if err == io.ErrUnexpectedEOF {
		return "ErrUnexpectedEOF"
	}
	if err == gzip.ErrChecksum {
		return "ErrChecksum"
	}
	if err == gzip.ErrHeader {
		return "ErrHeader"
	}
	return "other: " + err.Error()
}

func header(h gzip.Header) string {
	return fmt.Sprintf("name=%q comment=%q extra=%x(nil=%v) mtime=%d/%v os=%d", h.Name, h.Comment, h.Extra, h.Extra == nil, h.ModTime.Unix(), h.ModTime.IsZero(), h.OS)
}

// readAll reads r in reads of size chunk, then once more.
func readAll(zr *gzip.Reader, chunk int) string {
	var out []byte
	buf := make([]byte, chunk)
	var err error
	for i := 0; i < 1000000; i++ {
		var n int
		n, err = zr.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			break
		}
	}
	n, err2 := zr.Read(buf)
	return fmt.Sprintf("len=%d sum=%d err=%s again=%d,%s close=%s", len(out), sum(out), describe(err), n, describe(err2), describe(zr.Close()))
}

func decode(b []byte, chunk int) string {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return "new: " + describe(err)
	}
	return header(zr.Header) + " " + readAll(zr, chunk)
}

func decodeOnly(b []byte) string {
	src := &onlyReader{r: bytes.NewReader(b)}
	zr, err := gzip.NewReader(src)
	if err != nil {
		return "new: " + describe(err)
	}
	return readAll(zr, 4096)
}

func compress(level int, in []byte, chunk int, flush bool) []byte {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		fmt.Println("  new:", err)
		return nil
	}
	zw.Name = "file.txt"
	zw.Comment = "level test"
	zw.ModTime = time.Unix(1700000000, 0)
	zw.OS = 3
	for i := 0; i < len(in); i += chunk {
		end := i + chunk
		if end > len(in) {
			end = len(in)
		}
		if _, err := zw.Write(in[i:end]); err != nil {
			fmt.Println("  write:", err)
		}
		if flush && i/chunk == 2 {
			if err := zw.Flush(); err != nil {
				fmt.Println("  flush:", err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		fmt.Println("  close:", err)
	}
	return buf.Bytes()
}

func show(label string, b []byte) {
	if len(b) <= 80 {
		fmt.Printf("%s len=%d %x\n", label, len(b), b)
	} else {
		fmt.Printf("%s len=%d sum=%d\n", label, len(b), sum(b))
	}
}

// member writes one gzip member with the given name and content.
func member(name string, data string) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Name = name
	zw.Write([]byte(data))
	zw.Close()
	return buf.Bytes()
}

// Streams made by other tools: the gzip tool (-9, name and mtime),
// Python's gzip module (name, mtime, OS 255) and an empty member.
var external = []string{
	"1f8b080800105e5f020368656c6c6f2e74787400cb48cdc9c957482bcacf5528c9485548afca2c5028c9cfcfe1cac9cc4b552829cfc7c20000802ac8a634000000",
	"1f8b0808d202964900ff70792e747874002bc94855282ccd4cce56482aca2fcf5348cbaf50c82acd2d2856c82f4b2d5228c94855c849acaa5448c94f077346d58eaa1d554bbe5a00bc7d25bb70030000",
	"1f8b08000000000000ff03000000000000000000",
}

func main() {
	inputs := corpus()
	// every level, whole and in chunks with a Flush
	for level := -2; level <= 9; level++ {
		for ii, in := range inputs {
			for _, chunk := range []int{1 << 30, 3000} {
				comp := compress(level, in, chunk, chunk == 3000)
				show(fmt.Sprintf("level=%d in=%d chunk=%d", level, ii, chunk), comp)
				zr, err := gzip.NewReader(bytes.NewReader(comp))
				if err != nil {
					fmt.Println("  new:", describe(err))
					continue
				}
				out, err := io.ReadAll(zr)
				if !bytes.Equal(out, in) || err != nil {
					fmt.Println("  round trip differs:", describe(err))
				}
				if ii == 2 {
					fmt.Println("  ", header(zr.Header))
				}
			}
		}
	}
	for _, level := range []int{-3, 10} {
		var buf bytes.Buffer
		_, err := gzip.NewWriterLevel(&buf, level)
		fmt.Println("level", level, err)
	}

	// header variants
	type hv struct {
		name, comment string
		extra         []byte
		mtime         time.Time
		os            byte
	}
	variants := []hv{
		{},
		{name: "a.txt", os: 255},
		{name: "café ñ", comment: "Grüße", os: 0},
		{name: "日本", os: 1},
		{comment: "nul\x00inside"},
		{extra: []byte{}},
		{extra: []byte{'A', 'B', 2, 0, 1, 2}, mtime: time.Unix(1, 0)},
		{extra: make([]byte, 70000)},
		{mtime: time.Unix(-5, 0)},
		{mtime: time.Unix(1<<33, 0)},
	}
	for i, v := range variants {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		zw.Name = v.name
		zw.Comment = v.comment
		//gbc:clone
		zw.Extra = v.extra
		zw.ModTime = v.mtime
		if v.os != 0 {
			zw.OS = v.os
		}
		_, werr := zw.Write([]byte("header variant"))
		cerr := zw.Close()
		fmt.Printf("variant %d write=%v close=%v\n", i, werr, cerr)
		show("  bytes", buf.Bytes())
		if werr == nil {
			fmt.Println("  ", decode(buf.Bytes(), 4096))
		}
	}

	// streams from other tools, in reads of several sizes and from a
	// source that is not an io.ByteReader
	for i, s := range external {
		b, _ := hex.DecodeString(s)
		for _, chunk := range []int{1, 7, 4096} {
			fmt.Println("external", i, chunk, decode(b, chunk))
		}
		fmt.Println("external only", i, decodeOnly(b))
	}

	// a hand-made header with FHCRC (and FTEXT), right and wrong
	for _, good := range []bool{true, false} {
		hdr := []byte{0x1f, 0x8b, 8, 0x1a, 0, 0, 0, 0, 0, 7}
		hdr = append(hdr, "named\x00comment\x00"...)
		c := crc32.ChecksumIEEE(hdr)
		if !good {
			c++
		}
		hdr = append(hdr, byte(c), byte(c>>8))
		body := member("", "with a header crc")
		hdr = append(hdr, body[10:]...)
		fmt.Println("fhcrc", good, decode(hdr, 4096))
	}

	// multistream
	ms := append(append(member("one", "first member "), member("two", "second member ")...), member("three", "third")...)
	fmt.Println("multi", decode(ms, 4096))
	fmt.Println("multi only", decodeOnly(ms))
	{
		src := bytes.NewReader(ms)
		zr, err := gzip.NewReader(src)
		fmt.Println("single new", describe(err))
		for i := 0; i < 5; i++ {
			zr.Multistream(false)
			out, err := io.ReadAll(zr)
			fmt.Printf("  member %d %q %q %s left=%d\n", i, zr.Name, out, describe(err), src.Len())
			if err := zr.Reset(src); err != nil {
				fmt.Println("  reset:", describe(err), zr.Name)
				break
			}
		}
	}
	fmt.Println("trailing junk", decode(append(member("j", "junk follows"), "junk"...), 4096))
	fmt.Println("trailing zeros", decode(append(member("z", "zeros follow"), make([]byte, 30)...), 4096))
	fmt.Println("trailing magic", decode(append(member("m", "magic follows"), 0x1f, 0x8b), 4096))

	// truncations and corruptions of a small member
	small := compress(6, []byte("hello, hello, hello world; truncated and corrupted"), 1<<30, false)
	for n := 0; n < len(small); n++ {
		fmt.Println("trunc", n, decode(small[:n], 4096))
	}
	for i := 0; i < len(small); i++ {
		b := append([]byte{}, small...)
		b[i] ^= 0x41
		fmt.Println("flip", i, decode(b, 4096))
	}
	fmt.Println("bad method", decode([]byte{0x1f, 0x8b, 7, 0, 0, 0, 0, 0, 0, 0}, 10))
	fmt.Println("empty", decode([]byte{}, 10))
	fmt.Println("long name", decode(append([]byte{0x1f, 0x8b, 8, 8, 0, 0, 0, 0, 0, 0}, bytes.Repeat([]byte("n"), 600)...), 10))

	// Reader.Reset reuses the reader
	{
		zr, _ := gzip.NewReader(bytes.NewReader(member("first", "aaaa")))
		fmt.Println("reuse 1", zr.Name, readAll(zr, 100))
		err := zr.Reset(bytes.NewReader(member("second", "bbbb")))
		fmt.Println("reuse 2", describe(err), zr.Name, readAll(zr, 100))
		err = zr.Reset(bytes.NewReader([]byte("not gzip at all")))
		fmt.Println("reuse 3", describe(err), zr.Name)
	}

	// Writer: Flush with nothing written, Reset, Close twice, after Close
	{
		var b1, b2 bytes.Buffer
		zw := gzip.NewWriter(&b1)
		zw.Name = "flushed"
		fmt.Println("flush", zw.Flush())
		show("  after flush", b1.Bytes())
		zw.Write([]byte("abc"))
		fmt.Println("close", zw.Close(), zw.Close(), zw.Flush())
		n, err := zw.Write([]byte("more"))
		fmt.Println("write after close", n, err)
		show("  closed", b1.Bytes())
		zw.Reset(&b2)
		fmt.Printf("reset header %q %d\n", zw.Name, zw.OS)
		zw.Write([]byte("abc"))
		zw.Close()
		show("  reset", b2.Bytes())
	}
	// a failing writer
	for _, limit := range []int{0, 5, 10, 12, 30, 1000} {
		fw := &failWriter{n: limit}
		zw := gzip.NewWriter(fw)
		zw.Name = "failing.txt"
		var errs []string
		for i := 0; i < 10; i++ {
			if _, err := zw.Write(inputs[4][i*2000 : (i+1)*2000]); err != nil {
				errs = append(errs, "w:"+err.Error())
			}
		}
		if err := zw.Flush(); err != nil {
			errs = append(errs, "f:"+err.Error())
		}
		if err := zw.Close(); err != nil {
			errs = append(errs, "c:"+err.Error())
		}
		fmt.Println("fail", limit, len(errs), errs)
	}
	// io.Copy through both
	{
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		io.Copy(zw, bytes.NewReader(inputs[7]))
		zw.Close()
		zr, _ := gzip.NewReader(bytes.NewReader(buf.Bytes()))
		var out bytes.Buffer
		n, err := io.Copy(&out, zr)
		fmt.Println("io.Copy", len(buf.Bytes()), sum(buf.Bytes()), n, err, bytes.Equal(out.Bytes(), inputs[7]))
	}
}
`

// TestStdDifferentialZlib: compress/zlib (M71 T5) at levels -2..9 over a
// deterministic corpus, with and without a dictionary, whole and in
// chunks with a Flush: the bytes equal Go's and decode back; streams
// made by Python's zlib (levels 1 and 9, a dictionary, a 1 KiB window)
// in reads of several sizes, from a source that is not an
// io.ByteReader, with a missing or wrong dictionary (ErrDictionary);
// every truncation and a corrupted copy at each byte, with and without
// a dictionary; hand-made headers (methods, windows, check bits);
// Resetter; Writer Flush before writing, Close twice, writes after
// Close, Reset, a failing writer, io.Copy both ways.
func TestStdDifferentialZlib(t *testing.T) {
	goDiffRun(t, zlibProg)
}

const zlibProg = `package main

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/hex"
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
	random := make([]byte, 70000)
	for i := range random {
		random[i] = byte(r.next())
	}
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "zlib ", "adler ", "\n"}
	var text []byte
	for len(text) < 100000 {
		text = append(text, words[r.next()%uint64(len(words))]...)
	}
	runs := make([]byte, 0, 50000)
	for len(runs) < 50000 {
		c := byte(r.next() % 4)
		n := int(r.next()%300) + 1
		for i := 0; i < n; i++ {
			runs = append(runs, 'a'+c)
		}
	}
	return [][]byte{
		nil,
		[]byte("a"),
		[]byte("hello, hello, hello world"),
		append([]byte{}, text[:65536]...),
		text,
		append([]byte{}, random[:300]...),
		random,
		runs,
	}
}

// onlyReader hides the io.ByteReader of its reader.
type onlyReader struct{ r *bytes.Reader }

func (o *onlyReader) Read(p []byte) (int, error) { return o.r.Read(p) }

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

func describe(err error) string {
	if err == nil {
		return "<nil>"
	}
	if e, ok := err.(flate.CorruptInputError); ok {
		return fmt.Sprintf("CorruptInputError(%d)", int64(e))
	}
	if err == io.EOF {
		return "EOF"
	}
	if err == io.ErrUnexpectedEOF {
		return "ErrUnexpectedEOF"
	}
	if err == zlib.ErrChecksum {
		return "ErrChecksum"
	}
	if err == zlib.ErrHeader {
		return "ErrHeader"
	}
	if err == zlib.ErrDictionary {
		return "ErrDictionary"
	}
	return "other: " + err.Error()
}

// readAll reads r in reads of size chunk, then once more.
func readAll(zr io.ReadCloser, chunk int) string {
	var out []byte
	buf := make([]byte, chunk)
	var err error
	for i := 0; i < 1000000; i++ {
		var n int
		n, err = zr.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			break
		}
	}
	n, err2 := zr.Read(buf)
	return fmt.Sprintf("len=%d sum=%d err=%s again=%d,%s close=%s", len(out), sum(out), describe(err), n, describe(err2), describe(zr.Close()))
}

func decode(b []byte, dict []byte, chunk int) string {
	zr, err := zlib.NewReaderDict(bytes.NewReader(b), dict)
	if err != nil {
		return "new: " + describe(err)
	}
	return readAll(zr, chunk)
}

func compress(level int, dict []byte, in []byte, chunk int, flush bool) []byte {
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevelDict(&buf, level, dict)
	if err != nil {
		fmt.Println("  new:", err)
		return nil
	}
	for i := 0; i < len(in); i += chunk {
		end := i + chunk
		if end > len(in) {
			end = len(in)
		}
		if _, err := zw.Write(in[i:end]); err != nil {
			fmt.Println("  write:", err)
		}
		if flush && i/chunk == 2 {
			if err := zw.Flush(); err != nil {
				fmt.Println("  flush:", err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		fmt.Println("  close:", err)
	}
	return buf.Bytes()
}

func show(label string, b []byte) {
	if len(b) <= 80 {
		fmt.Printf("%s len=%d %x\n", label, len(b), b)
	} else {
		fmt.Printf("%s len=%d sum=%d\n", label, len(b), sum(b))
	}
}

// Streams made by Python's zlib (levels 1 and 9, a dictionary, a
// 1 KiB window) of "the quick brown fox jumps over the lazy dog " x20.
var external = []string{
	"78012bc94855282ccd4cce56482aca2fcf5348cbaf50c82acd2d2856c82f4b2d5228c94855c849acaa5448c94f077346d58e86c3687a203f5f0000aa6a4204",
	"78da2bc94855282ccd4cce56482aca2fcf5348cbaf50c82acd2d2856c82f4b2d5228014ae72456552aa4e4a78339a36a47d58eaa255f2d00aa6a4204",
	"78bb478e07342bc11452c82acd2d2856c82f4b2d520049e72456552aa4e4a72b8caa1d553baa9632b500aa6a4204",
	"28912bc94855282ccd4cce56482aca2fcf5348cbaf50c82acd2d2856c82f4b2d5228c94855c849acaa5448c94f077346d58eaa1d554bbe5a00aa6a4204",
}

// truncs decodes truncated and corrupted copies of a small stream.
func truncs(d []byte) {
	small := compress(6, d, []byte("hello, hello, hello world; truncated and corrupted"), 1<<30, false)
	for n := 0; n < len(small); n++ {
		fmt.Println("trunc", n, decode(small[:n], d, 4096))
	}
	for i := 0; i < len(small); i++ {
		b := append([]byte{}, small...)
		b[i] ^= 0x41
		fmt.Println("flip", i, decode(b, d, 4096))
	}
}

func main() {
	inputs := corpus()
	dict := []byte("the quick brown fox jumps over the lazy dog zlib adler")
	var none []byte
	// every level, with and without a dictionary, whole and in chunks
	// with a Flush
	for level := -2; level <= 9; level++ {
		for ii, in := range inputs {
			for _, chunk := range []int{1 << 30, 3000} {
				for _, useDict := range []bool{false, true} {
					var d []byte
					if useDict {
						d = append(d, dict...)
					}
					comp := compress(level, d, in, chunk, chunk == 3000)
					show(fmt.Sprintf("level=%d in=%d chunk=%d dict=%v", level, ii, chunk, useDict), comp)
					zr, err := zlib.NewReaderDict(bytes.NewReader(comp), d)
					if err != nil {
						fmt.Println("  new:", describe(err))
						continue
					}
					out, err := io.ReadAll(zr)
					if !bytes.Equal(out, in) || err != nil {
						fmt.Println("  round trip differs:", describe(err))
					}
				}
			}
		}
	}
	for _, level := range []int{-3, 10} {
		var buf bytes.Buffer
		_, err := zlib.NewWriterLevel(&buf, level)
		fmt.Println("level", level, err)
	}

	// streams from Python's zlib
	for i, s := range external {
		b, _ := hex.DecodeString(s)
		for _, chunk := range []int{1, 7, 4096} {
			fmt.Println("external", i, chunk, decode(b, []byte("the quick brown fox"), chunk))
		}
		zr, err := zlib.NewReader(&onlyReader{r: bytes.NewReader(b)})
		if err != nil {
			fmt.Println("external only", i, describe(err))
		} else {
			fmt.Println("external only", i, readAll(zr, 4096))
		}
		fmt.Println("external no dict", i, decode(b, []byte{}, 4096))
		fmt.Println("external wrong dict", i, decode(b, []byte("the quick brown cat"), 4096))
	}

	// truncations and corruptions of a small stream, with and without a
	// dictionary
	truncs(none)
	truncs(dict)
	// hand-made headers: every first byte with a valid check, bad check
	for cmf := 0; cmf < 256; cmf += 7 {
		h := []byte{byte(cmf), 0}
		h[1] = byte(31 - (int(h[0])<<8)%31)
		if h[1] == 31 {
			h[1] = 0
		}
		fmt.Println("cmf", cmf, decode(append(h, 3, 0, 0, 0, 0, 1), none, 10))
	}
	fmt.Println("bad check", decode([]byte{0x78, 0x9d, 3, 0, 0, 0, 0, 1}, none, 10))
	fmt.Println("empty", decode([]byte{}, none, 10))
	fmt.Println("trailing", decode(append(compress(6, none, []byte("trailing data"), 1<<30, false), "junk"...), none, 10))

	// Resetter
	{
		r, err := zlib.NewReader(bytes.NewReader(compress(6, none, []byte("first"), 1<<30, false)))
		fmt.Println("reset new", describe(err))
		out, err := io.ReadAll(r)
		fmt.Printf("  %q %s\n", out, describe(err))
		err = r.(zlib.Resetter).Reset(bytes.NewReader(compress(6, dict, []byte("second with the quick brown fox"), 1<<30, false)), dict)
		fmt.Println("reset", describe(err))
		out, err = io.ReadAll(r)
		fmt.Printf("  %q %s\n", out, describe(err))
		err = r.(zlib.Resetter).Reset(bytes.NewReader([]byte{1, 2}), none)
		fmt.Println("reset bad", describe(err))
		out, err = io.ReadAll(r)
		fmt.Printf("  %q %s %s\n", out, describe(err), describe(r.Close()))
	}

	// Writer: Flush with nothing written, Reset, Close twice, after Close
	{
		var b1, b2 bytes.Buffer
		zw, _ := zlib.NewWriterLevelDict(&b1, 9, dict)
		fmt.Println("flush", zw.Flush())
		show("  after flush", b1.Bytes())
		zw.Write([]byte("abc the quick"))
		fmt.Println("close", zw.Close(), zw.Close())
		n, err := zw.Write([]byte("more"))
		fmt.Println("write after close", n, err)
		n, err = zw.Write([]byte{})
		fmt.Println("empty write after close", n, err)
		show("  closed", b1.Bytes())
		zw.Reset(&b2)
		zw.Write([]byte("abc the quick"))
		zw.Close()
		show("  reset", b2.Bytes())
		fmt.Println("  equal", bytes.Equal(b1.Bytes()[:2], b2.Bytes()[:2]))
	}
	// a writer that never writes: Close writes header and trailer
	{
		var b bytes.Buffer
		zw := zlib.NewWriter(&b)
		zw.Close()
		show("never written", b.Bytes())
	}
	// a failing writer
	for _, limit := range []int{0, 1, 2, 6, 30, 1000} {
		fw := &failWriter{n: limit}
		zw, _ := zlib.NewWriterLevelDict(fw, 5, dict)
		var errs []string
		for i := 0; i < 10; i++ {
			if _, err := zw.Write(inputs[4][i*2000 : (i+1)*2000]); err != nil {
				errs = append(errs, "w:"+err.Error())
			}
		}
		if err := zw.Flush(); err != nil {
			errs = append(errs, "f:"+err.Error())
		}
		if err := zw.Close(); err != nil {
			errs = append(errs, "c:"+err.Error())
		}
		fmt.Println("fail", limit, len(errs), errs)
	}
	// io.Copy through both
	{
		var buf bytes.Buffer
		zw := zlib.NewWriter(&buf)
		io.Copy(zw, bytes.NewReader(inputs[7]))
		zw.Close()
		zr, _ := zlib.NewReader(bytes.NewReader(buf.Bytes()))
		var out bytes.Buffer
		n, err := io.Copy(&out, zr)
		fmt.Println("io.Copy", len(buf.Bytes()), sum(buf.Bytes()), n, err, bytes.Equal(out.Bytes(), inputs[7]))
	}
}
`

const gzipFuzzProg = `package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// onlyReader hides the io.ByteReader of its reader.
type onlyReader struct{ r *bytes.Reader }

func (o *onlyReader) Read(p []byte) (int, error) { return o.r.Read(p) }

// drain reads r in reads of size bytes (at most 1 MiB of output).
func drain(r io.Reader, size int) ([]byte, error) {
	var out []byte
	buf := make([]byte, size)
	for len(out) < 1<<20 {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			return out, err
		}
	}
	return out, nil
}

// gzipAnswer: data[0] bit 0 multistream off, bit 1 a source that is not
// an io.ByteReader, the rest the read size.
func gzipAnswer(data []byte) string {
	size := int(data[0]>>2)*37 + 1
	var src io.Reader
	if data[0]&2 != 0 {
		src = &onlyReader{r: bytes.NewReader(data[1:])}
	} else {
		src = bytes.NewReader(data[1:])
	}
	zr, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Sprintf("new %v\n", err)
	}
	if data[0]&1 != 0 {
		zr.Multistream(false)
	}
	out, err := drain(zr, size)
	return fmt.Sprintf("%q %q %x %d %d %x %v %v\n", zr.Name, zr.Comment, zr.Extra, zr.ModTime.Unix(), zr.OS, out, err, zr.Close())
}

// zlibAnswer: data[0] bit 0 a dictionary, bit 1 a source that is not
// an io.ByteReader, the rest the read size.
func zlibAnswer(data []byte) string {
	size := int(data[0]>>2)*37 + 1
	dict := []byte{}
	if data[0]&1 != 0 {
		dict = []byte("the quick brown fox jumps over the lazy dog")
	}
	var src io.Reader
	if data[0]&2 != 0 {
		src = &onlyReader{r: bytes.NewReader(data[1:])}
	} else {
		src = bytes.NewReader(data[1:])
	}
	zr, err := zlib.NewReaderDict(src, dict)
	if err != nil {
		return fmt.Sprintf("new %v\n", err)
	}
	out, err := drain(zr, size)
	return fmt.Sprintf("%x %v %v\n", out, err, zr.Close())
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		line := sc.Text()
		if len(line) < 2 {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		data, err := hex.DecodeString(line[1:])
		if err != nil || len(data) < 1 {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		if line[0] == 'g' {
			fmt.Print(gzipAnswer(data))
		} else {
			fmt.Print(zlibAnswer(data))
		}
		fmt.Println(".")
	}
}
`

// FuzzGzip: compress/gzip decodes arbitrary bytes to Go's header, output
// and error (M71 T5); the first byte picks the read size, a source that
// is not an io.ByteReader and Multistream(false). Run with go test
// ./internal/driver -run '^$' -fuzz FuzzGzip.
func FuzzGzip(f *testing.F) {
	f.Add([]byte{0, 0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 0xff, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	for i, level := range []int{-2, 0, 1, 6, 9} {
		var buf bytes.Buffer
		w, _ := gzip.NewWriterLevel(&buf, level)
		w.Name = "seed.txt"
		w.Comment = "fuzz"
		w.Extra = []byte{'A', 'B', 1, 0, 7}
		w.Write([]byte("hello, hello, hello world; the quick brown fox"))
		w.Flush()
		w.Write(bytes.Repeat([]byte("ab"), 300))
		w.Close()
		w2 := gzip.NewWriter(&buf)
		w2.Write([]byte("second member"))
		w2.Close()
		f.Add(append([]byte{byte(i)<<2 | byte(i%4)}, buf.Bytes()...))
	}
	c := startCoproc(f, "gzipzlib", gzipFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 1 || len(data) > 8192 {
			return
		}
		got := c.ask(t, "g"+fmt.Sprintf("%x", data))
		if want := goGzipAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// FuzzZlib: compress/zlib decodes arbitrary bytes to Go's output and
// error (M71 T5); the first byte picks the read size, a dictionary and
// a source that is not an io.ByteReader. Run with go test
// ./internal/driver -run '^$' -fuzz FuzzZlib.
func FuzzZlib(f *testing.F) {
	f.Add([]byte{0, 0x78, 0x9c, 3, 0, 0, 0, 0, 1})
	dict := []byte("the quick brown fox jumps over the lazy dog")
	for i, level := range []int{-2, 0, 1, 6, 9} {
		for _, useDict := range []bool{false, true} {
			var buf bytes.Buffer
			var w *zlib.Writer
			flag := byte(0)
			if useDict {
				w, _ = zlib.NewWriterLevelDict(&buf, level, dict)
				flag = 1
			} else {
				w, _ = zlib.NewWriterLevel(&buf, level)
			}
			w.Write([]byte("hello, hello, hello world; the quick brown fox"))
			w.Flush()
			w.Write(bytes.Repeat([]byte("ab"), 300))
			w.Close()
			f.Add(append([]byte{byte(i)<<2 | flag | byte(i%2)<<1}, buf.Bytes()...))
		}
	}
	c := startCoproc(f, "gzipzlib", gzipFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 1 || len(data) > 8192 {
			return
		}
		got := c.ask(t, "z"+fmt.Sprintf("%x", data))
		if want := goZlibAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// The coproc's answers in Go.

// gzOnlyReader hides the io.ByteReader of its reader.
type gzOnlyReader struct{ r *bytes.Reader }

func (o *gzOnlyReader) Read(p []byte) (int, error) { return o.r.Read(p) }

// gzDrain reads r in reads of size bytes (at most 1 MiB of output).
func gzDrain(r io.Reader, size int) ([]byte, error) {
	var out []byte
	buf := make([]byte, size)
	for len(out) < 1<<20 {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			return out, err
		}
	}
	return out, nil
}

func goGzipAnswer(data []byte) string {
	size := int(data[0]>>2)*37 + 1
	var src io.Reader
	if data[0]&2 != 0 {
		src = &gzOnlyReader{r: bytes.NewReader(data[1:])}
	} else {
		src = bytes.NewReader(data[1:])
	}
	zr, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Sprintf("new %v\n", err)
	}
	if data[0]&1 != 0 {
		zr.Multistream(false)
	}
	out, err := gzDrain(zr, size)
	return fmt.Sprintf("%q %q %x %d %d %x %v %v\n", zr.Name, zr.Comment, zr.Extra, zr.ModTime.Unix(), zr.OS, out, err, zr.Close())
}

func goZlibAnswer(data []byte) string {
	size := int(data[0]>>2)*37 + 1
	dict := []byte{}
	if data[0]&1 != 0 {
		dict = []byte("the quick brown fox jumps over the lazy dog")
	}
	var src io.Reader
	if data[0]&2 != 0 {
		src = &gzOnlyReader{r: bytes.NewReader(data[1:])}
	} else {
		src = bytes.NewReader(data[1:])
	}
	zr, err := zlib.NewReaderDict(src, dict)
	if err != nil {
		return fmt.Sprintf("new %v\n", err)
	}
	out, err := gzDrain(zr, size)
	return fmt.Sprintf("%x %v %v\n", out, err, zr.Close())
}
