package driver_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestStdDifferentialZip: archive/zip (M71 T7). An archive written by
// GBC (Deflate and Store entries over a deterministic corpus, Modified
// times, comments, a directory, UTF-8 and non-UTF-8 names, Extra,
// CreateRaw, SetComment, Flush; ErrAlgorithm, a long name, Close twice)
// equals Go's bytes and lists back; Writer.Copy of every entry after
// SetOffset; a failing writer at several limits; an empty, a garbage,
// truncated and corrupted archive (ErrFormat, ErrChecksum, flate
// errors); every archive in Go's archive/zip testdata (zip64, data
// descriptors with and without signature, prefixes, trailing junk, bad
// base offsets, times and UTF-8 from several tools) read with Go's
// headers, contents, offsets and errors; OpenReader.
func TestStdDifferentialZip(t *testing.T) {
	goDiffRun(t, zipProg, filepath.Join(runtime.GOROOT(), "src", "archive", "zip", "testdata"))
}

const zipProg = `package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"
)

func describe(err error) string {
	if err == nil {
		return "<nil>"
	}
	if err == io.EOF {
		return "EOF"
	}
	if err == io.ErrUnexpectedEOF {
		return "ErrUnexpectedEOF"
	}
	if err == zip.ErrFormat {
		return "ErrFormat"
	}
	if err == zip.ErrAlgorithm {
		return "ErrAlgorithm"
	}
	if err == zip.ErrChecksum {
		return "ErrChecksum"
	}
	if err == zip.ErrInsecurePath {
		return "ErrInsecurePath"
	}
	return "other: " + err.Error()
}

func sum(b []byte) string {
	return fmt.Sprintf("len=%d crc=%08x", len(b), crc32.ChecksumIEEE(b))
}

func timeStr(t time.Time) string {
	if t.IsZero() {
		return "zero"
	}
	return t.Format(time.RFC3339Nano)
}

// list prints an archive's entries and their contents.
func list(name string, data []byte, size int64, chunk int) {
	var src io.ReaderAt = bytes.NewReader(data)
	r, err := zip.NewReader(src, size)
	if err != nil && err != zip.ErrInsecurePath {
		fmt.Printf("%s: open %s\n", name, describe(err))
		return
	}
	if err != nil {
		fmt.Printf("%s: open %s\n", name, describe(err))
	}
	fmt.Printf("%s: %d files comment=%q\n", name, len(r.File), r.Comment)
	buf := make([]byte, chunk)
	for i, f := range r.File {
		if i >= 40 {
			break
		}
		fmt.Printf("  %q comment=%q nonutf8=%v ver=%d/%d flags=%x method=%d mod=%s modtime=%s dos=%d/%d crc=%08x sizes=%d/%d/%d/%d extra=%x attrs=%x mode=%v\n",
			f.Name, f.Comment, f.NonUTF8, f.CreatorVersion, f.ReaderVersion, f.Flags, f.Method,
			timeStr(f.Modified), timeStr(f.ModTime()), f.ModifiedDate, f.ModifiedTime, f.CRC32,
			f.CompressedSize, f.UncompressedSize, f.CompressedSize64, f.UncompressedSize64,
			f.Extra, f.ExternalAttrs, f.Mode())
		off, err := f.DataOffset()
		fmt.Printf("    offset %d %s\n", off, describe(err))
		rc, err := f.Open()
		if err != nil {
			fmt.Printf("    open %s\n", describe(err))
			continue
		}
		crc := crc32.NewIEEE()
		n := 0
		for n < 1<<22 {
			k, err := rc.Read(buf)
			crc.Write(buf[:k])
			n += k
			if err != nil {
				if err != io.EOF {
					fmt.Printf("    read %s\n", describe(err))
				}
				break
			}
		}
		fmt.Printf("    data n=%d crc=%08x close=%s\n", n, crc.Sum32(), describe(rc.Close()))
		raw, err := f.OpenRaw()
		if err == nil {
			b, err := io.ReadAll(raw)
			fmt.Printf("    raw %s %s\n", sum(b), describe(err))
		}
		fi := f.FileInfo()
		fmt.Printf("    info %q %d %v %v %s\n", fi.Name(), fi.Size(), fi.Mode(), fi.IsDir(), timeStr(fi.ModTime()))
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

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func corpus() []string {
	r := &rng{s: 88172645463325252}
	random := make([]byte, 20000)
	for i := range random {
		random[i] = byte(r.next())
	}
	words := []string{"zip ", "archive ", "entry ", "deflate ", "store ", "\n"}
	var text strings.Builder
	for text.Len() < 100000 {
		text.WriteString(words[r.next()%uint64(len(words))])
	}
	return []string{"", "a", "hello, hello, hello world", text.String(), string(random)}
}

func dump(name string, b []byte) {
	fmt.Printf("%s: %s\n", name, sum(b))
	if len(b) <= 600 {
		fmt.Printf("  %x\n", b)
	}
}

func writers() []byte {
	t0 := time.Date(2020, 5, 17, 10, 30, 42, 0, time.UTC)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, c := range corpus() {
		w, err := zw.Create(fmt.Sprintf("file%d.txt", i))
		if err != nil {
			fmt.Println("create", err)
			continue
		}
		n, err := w.Write([]byte(c))
		fmt.Println("write", i, n, describe(err))
	}
	for i, c := range corpus() {
		h := &zip.FileHeader{Name: fmt.Sprintf("stored%d.bin", i), Method: zip.Store, Modified: t0, Comment: "c"}
		h.SetMode(0o640)
		w, err := zw.CreateHeader(h)
		if err != nil {
			fmt.Println("createheader", err)
			continue
		}
		// (GBC: the entry writer is written with Write; io.Copy into it
		// is a translate error)
		n, err := w.Write([]byte(c[:len(c)/2]))
		n2, err2 := w.Write([]byte(c[len(c)/2:]))
		fmt.Println("parts", i, n+n2, describe(err), describe(err2))
	}
	h := &zip.FileHeader{Name: "dir/", Modified: t0}
	h.SetMode(fs.ModeDir | 0o755)
	w, err := zw.CreateHeader(h)
	n, err2 := w.Write([]byte{})
	n2, err3 := w.Write([]byte("x"))
	fmt.Println("dir", describe(err), n, describe(err2), n2, describe(err3))
	u := &zip.FileHeader{Name: "ünïcode/名前.txt", Method: zip.Deflate, Comment: "ç"}
	u.SetModTime(t0)
	w, _ = zw.CreateHeader(u)
	w.Write([]byte("unicode"))
	nu := &zip.FileHeader{Name: "caf\xe9.txt", NonUTF8: true, Method: zip.Store, Extra: []byte{0xfe, 0xca, 2, 0, 1, 2}}
	w, _ = zw.CreateHeader(nu)
	w.Write([]byte("latin-1"))
	rawData := []byte("raw stored bytes")
	rh := &zip.FileHeader{Name: "raw.bin", Method: zip.Store, CRC32: crc32.ChecksumIEEE(rawData), CompressedSize64: uint64(len(rawData)), UncompressedSize64: uint64(len(rawData))}
	w, err = zw.CreateRaw(rh)
	fmt.Println("raw", describe(err))
	w.Write(rawData)
	bad := &zip.FileHeader{Name: "bad", Method: 99}
	_, err = zw.CreateHeader(bad)
	fmt.Println("bad method", describe(err))
	long := &zip.FileHeader{Name: strings.Repeat("n", 70000)}
	_, err = zw.CreateHeader(long)
	fmt.Println("long name", describe(err))
	fmt.Println("comment", describe(zw.SetComment("archive comment")), describe(zw.SetComment(strings.Repeat("c", 70000))))
	fmt.Println("flush", describe(zw.Flush()))
	fmt.Println("close", describe(zw.Close()), describe(zw.Close()))
	out := buf.Bytes()
	dump("writer", out)
	list("writer", out, int64(len(out)), 777)
	return out
}

func copies(src []byte) {
	var r io.ReaderAt = bytes.NewReader(src)
	zr, err := zip.NewReader(r, int64(len(src)))
	if err != nil {
		fmt.Println("copy open", err)
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	zw.SetOffset(5)
	for _, f := range zr.File {
		if err := zw.Copy(f); err != nil {
			fmt.Println("copy", f.Name, describe(err))
		}
	}
	zw.Close()
	dump("copied", buf.Bytes())
	data := append([]byte("12345"), buf.Bytes()...)
	list("copied", data, int64(len(data)), 4096)
}

func failing() {
	for _, lim := range []int{0, 10, 100, 4000, 4096, 5000, 9000} {
		fw := &failWriter{n: lim}
		zw := zip.NewWriter(fw)
		h := &zip.FileHeader{Name: "s", Method: zip.Store}
		w, e1 := zw.CreateHeader(h)
		n, e2 := w.Write(bytes.Repeat([]byte("q"), 6000))
		e3 := zw.Flush()
		e4 := zw.Close()
		fmt.Println("fail", lim, describe(e1), n, describe(e2), describe(e3), describe(e4))
	}
}

func damaged(good []byte) {
	list("empty", []byte{}, 0, 100)
	list("garbage", []byte("this is not a zip file at all"), 29, 100)
	var r io.ReaderAt = bytes.NewReader(good)
	_, err := zip.NewReader(r, -1)
	fmt.Println("negative size:", describe(err))
	for _, n := range []int{22, 100, len(good) / 2, len(good) - 22, len(good) - 1} {
		list(fmt.Sprintf("trunc%d", n), good[:n], int64(n), 1000)
	}
	// The first entry's data and header bytes flipped.
	for _, off := range []int{8, 14, 18, 30, 40, 50, len(good) - 10} {
		b := append([]byte{}, good...)
		b[off] ^= 0x41
		list(fmt.Sprintf("flip%d", off), b, int64(len(b)), 1000)
	}
}

func testdata(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		fmt.Println("readdir:", err)
		return
	}
	for _, e := range ents {
		name := e.Name()
		data, err := os.ReadFile(dir + "/" + name)
		if err != nil {
			fmt.Println(name, err)
			continue
		}
		if strings.HasSuffix(name, ".base64") {
			d, err := base64.StdEncoding.DecodeString(string(data))
			if err != nil {
				fmt.Println(name, "base64:", err)
				continue
			}
			data = d
		} else if !strings.HasSuffix(name, ".zip") && !strings.HasSuffix(name, ".notzip") {
			continue
		}
		list(name, data, int64(len(data)), 512)
	}
	rc, err := zip.OpenReader(dir + "/test.zip")
	if err != nil {
		fmt.Println("openreader", err)
		return
	}
	fmt.Println("openreader", len(rc.File), rc.Comment, describe(rc.Close()))
	_, err = zip.OpenReader(dir + "/missing.zip")
	fmt.Println("openreader missing", err != nil)
}

func main() {
	good := writers()
	copies(good)
	failing()
	damaged(good)
	if len(os.Args) > 1 {
		testdata(os.Args[1])
	}
}
`

const zipFuzzProg = `package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"strings"
)

// zipAnswer lists an archive: data[0] picks the read size, the rest is
// the archive; each entry's header, the crc of its contents and the
// errors.
func zipAnswer(data []byte) string {
	size := int(data[0])*7 + 1
	var src io.ReaderAt = bytes.NewReader(data[1:])
	r, err := zip.NewReader(src, int64(len(data)-1))
	if err != nil && err != zip.ErrInsecurePath {
		return fmt.Sprintf("open %v\n", err)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d %q\n", len(r.File), r.Comment)
	buf := make([]byte, size)
	budget := 1 << 18
	for i, f := range r.File {
		if i >= 32 {
			break
		}
		fmt.Fprintf(&sb, "%q %q %v %d %d %x %d %d %d %08x %d %d %d %d %x %x\n",
			f.Name, f.Comment, f.NonUTF8, f.CreatorVersion, f.ReaderVersion, f.Flags, f.Method,
			f.ModifiedDate, f.ModifiedTime, f.CRC32, f.CompressedSize, f.UncompressedSize,
			f.CompressedSize64, f.UncompressedSize64, f.Extra, f.ExternalAttrs)
		if !f.Modified.IsZero() {
			fmt.Fprintf(&sb, "mod %d\n", f.Modified.Unix())
		}
		off, err := f.DataOffset()
		fmt.Fprintf(&sb, "off %d %v\n", off, err)
		rc, err := f.Open()
		if err != nil {
			fmt.Fprintf(&sb, "open %v\n", err)
			continue
		}
		crc := crc32.NewIEEE()
		n := 0
		for budget > 0 {
			k, err := rc.Read(buf)
			crc.Write(buf[:k])
			n += k
			budget -= k + 64
			if err != nil {
				if err != io.EOF {
					fmt.Fprintf(&sb, "read %v\n", err)
				}
				break
			}
		}
		fmt.Fprintf(&sb, "data %d %08x %v\n", n, crc.Sum32(), rc.Close())
	}
	return sb.String()
}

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
		fmt.Print(zipAnswer(data))
		fmt.Println(".")
	}
}
`

// FuzzZip: archive/zip reads arbitrary bytes to Go's headers, contents
// and errors (M71 T7); the first byte picks the read size. Run with go
// test ./internal/driver -run '^$' -fuzz FuzzZip -fuzzminimizetime 2s.
func FuzzZip(f *testing.F) {
	t0 := time.Date(2020, 5, 17, 10, 30, 42, 0, time.UTC)
	for i, method := range []uint16{zip.Store, zip.Deflate} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: "a.txt", Method: method, Modified: t0, Comment: "c"})
		w.Write([]byte("hello, hello, hello world"))
		zw.Create("dir/")
		w, _ = zw.Create("b.txt")
		w.Write(bytes.Repeat([]byte("ab"), 100))
		zw.SetComment("archive")
		zw.Close()
		f.Add(append([]byte{byte(i * 9)}, buf.Bytes()...))
	}
	for _, name := range []string{"dd.zip", "go-with-datadesc-sig.zip", "zip64.zip", "test-prefix.zip", "crc32-not-streamed.zip", "time-go.zip"} {
		data, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "src", "archive", "zip", "testdata", name))
		if err == nil && len(data) <= 16384 {
			f.Add(append([]byte{3}, data...))
		}
	}
	c := startCoproc(f, "zip", zipFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 1 || len(data) > 16384 {
			return
		}
		got := c.ask(t, fmt.Sprintf("%x", data))
		if want := goZipAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// The coproc's answer in Go.

// goZipAnswer lists an archive: data[0] picks the read size, the rest is
// the archive; each entry's header, the crc of its contents and the
// errors.
func goZipAnswer(data []byte) string {
	size := int(data[0])*7 + 1
	var src io.ReaderAt = bytes.NewReader(data[1:])
	r, err := zip.NewReader(src, int64(len(data)-1))
	if err != nil && err != zip.ErrInsecurePath {
		return fmt.Sprintf("open %v\n", err)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d %q\n", len(r.File), r.Comment)
	buf := make([]byte, size)
	budget := 1 << 18
	for i, f := range r.File {
		if i >= 32 {
			break
		}
		fmt.Fprintf(&sb, "%q %q %v %d %d %x %d %d %d %08x %d %d %d %d %x %x\n",
			f.Name, f.Comment, f.NonUTF8, f.CreatorVersion, f.ReaderVersion, f.Flags, f.Method,
			f.ModifiedDate, f.ModifiedTime, f.CRC32, f.CompressedSize, f.UncompressedSize,
			f.CompressedSize64, f.UncompressedSize64, f.Extra, f.ExternalAttrs)
		if !f.Modified.IsZero() {
			fmt.Fprintf(&sb, "mod %d\n", f.Modified.Unix())
		}
		off, err := f.DataOffset()
		fmt.Fprintf(&sb, "off %d %v\n", off, err)
		rc, err := f.Open()
		if err != nil {
			fmt.Fprintf(&sb, "open %v\n", err)
			continue
		}
		crc := crc32.NewIEEE()
		n := 0
		for budget > 0 {
			k, err := rc.Read(buf)
			crc.Write(buf[:k])
			n += k
			budget -= k + 64
			if err != nil {
				if err != io.EOF {
					fmt.Fprintf(&sb, "read %v\n", err)
				}
				break
			}
		}
		fmt.Fprintf(&sb, "data %d %08x %v\n", n, crc.Sum32(), rc.Close())
	}
	return sb.String()
}
