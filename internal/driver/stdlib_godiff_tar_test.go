package driver_test

import (
	"archive/tar"
	"bytes"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestStdDifferentialTar: archive/tar (M71 T6). Archives written by GBC
// (USTAR, PAX with long names, sub-second times, records, xattrs and a
// global header, GNU with long names and links, base-256 numbers and
// times before the epoch, hard links) equal Go's bytes and list back;
// header errors (fields too long for the asked format, header-only
// types with data, TypeXHeader, NUL in names, ErrWriteTooLong, missed
// bytes), Flush, writes after Close, a failing writer; AddFS over an
// fstest.MapFS; FileInfoHeader and Header.FileInfo; truncations at and
// inside block edges and a flipped byte in each header field; every
// archive in Go's archive/tar testdata (USTAR, PAX, GNU, STAR, V7,
// sparse formats, incremental, bad headers; .base64 and .bz2 decoded)
// read with the same headers, contents and errors.
func TestStdDifferentialTar(t *testing.T) {
	goDiffRun(t, tarProg, filepath.Join(runtime.GOROOT(), "src", "archive", "tar", "testdata"))
}

const tarProg = `package main

import (
	"archive/tar"
	"bytes"
	"compress/bzip2"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"sync"
	"testing/fstest"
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
	if err == tar.ErrHeader {
		return "ErrHeader"
	}
	if err == tar.ErrWriteTooLong {
		return "ErrWriteTooLong"
	}
	if err == tar.ErrFieldTooLong {
		return "ErrFieldTooLong"
	}
	if err == tar.ErrWriteAfterClose {
		return "ErrWriteAfterClose"
	}
	if err == tar.ErrInsecurePath {
		return "ErrInsecurePath"
	}
	return "other: " + err.Error()
}

func keys(m map[string]string) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var sb strings.Builder
	for _, k := range ks {
		fmt.Fprintf(&sb, "%q=%q;", k, m[k])
	}
	return sb.String()
}

func timeStr(t time.Time) string {
	if t.IsZero() {
		return "zero"
	}
	return fmt.Sprintf("%d.%09d", t.Unix(), t.Nanosecond())
}

func headerStr(h *tar.Header) string {
	return fmt.Sprintf("type=%d name=%q link=%q size=%d mode=%o uid=%d gid=%d uname=%q gname=%q mtime=%s atime=%s ctime=%s dev=%d,%d format=%v pax=[%s] xattrs=[%s]",
		h.Typeflag, h.Name, h.Linkname, h.Size, h.Mode, h.Uid, h.Gid, h.Uname, h.Gname,
		timeStr(h.ModTime), timeStr(h.AccessTime), timeStr(h.ChangeTime), h.Devmajor, h.Devminor, h.Format, keys(h.PAXRecords), keys(h.Xattrs))
}

// readAll lists an archive: each header and a checksum of its contents.
func readAll(name string, data []byte, chunk int) {
	var src io.Reader = bytes.NewReader(data)
	tr := tar.NewReader(src)
	buf := make([]byte, chunk)
	for i := 0; i < 1000; i++ {
		h, err := tr.Next()
		if err != nil {
			fmt.Printf("%s: next %d: %s\n", name, i, describe(err))
			if h != nil {
				fmt.Printf("  header with error: %s\n", headerStr(h))
			}
			return
		}
		crc := crc32.NewIEEE()
		n := 0
		var rerr error
		for {
			k, err := tr.Read(buf)
			crc.Write(buf[:k])
			n += k
			if err != nil {
				if err != io.EOF {
					rerr = err
				}
				break
			}
			if n >= 1<<24 {
				// a sparse file of gigabytes of zeros: read its first
				// 16 MiB (all of it takes minutes under the sanitizers)
				fmt.Printf("  (stopped reading after %d bytes)\n", n)
				break
			}
		}
		failed := rerr != nil
		fmt.Printf("%s: %s\n  data n=%d crc=%08x err=%s\n", name, headerStr(h), n, crc.Sum32(), describe(rerr))
		if failed {
			return
		}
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

type entry struct {
	hdr  tar.Header
	data string
}

// write makes an archive of the entries and prints its checksum; the
// archive is listed again.
func write(name string, entries []entry) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for i := range entries {
		e := &entries[i]
		if err := tw.WriteHeader(&e.hdr); err != nil {
			fmt.Printf("%s: header %d: %s\n", name, i, describe(err))
			continue
		}
		n, err := tw.Write([]byte(e.data))
		if err != nil {
			fmt.Printf("%s: write %d: n=%d %s\n", name, i, n, describe(err))
		}
	}
	err := tw.Close()
	b := buf.Bytes()
	fmt.Printf("%s: close %s len=%d crc=%08x\n", name, describe(err), len(b), crc32.ChecksumIEEE(b))
	if len(b) <= 4096 {
		// The headers, block by block, without the zero runs.
		for off := 0; off < len(b); off += 512 {
			blk := b[off:min(off+512, len(b))]
			if bytes.Count(blk, []byte{0}) == len(blk) {
				continue
			}
			fmt.Printf("  blk %d: %q\n", off/512, bytes.TrimRight(blk, "\x00"))
		}
	}
	readAll(name+"/read", b, 100)
}

func mt(sec int64, nsec int64) time.Time { return time.Unix(sec, nsec) }

func writers() {
	t0 := mt(1500000000, 0)
	write("ustar", []entry{
		{tar.Header{Typeflag: tar.TypeReg, Name: "a.txt", Mode: 0o644, Uid: 1000, Gid: 1000, Uname: "user", Gname: "group", Size: 5, ModTime: t0, Format: tar.FormatUSTAR}, "hello"},
		{tar.Header{Typeflag: tar.TypeDir, Name: "dir/", Mode: 0o755, ModTime: t0, Format: tar.FormatUSTAR}, ""},
		{tar.Header{Typeflag: tar.TypeSymlink, Name: "dir/link", Linkname: "../a.txt", Mode: 0o777, ModTime: t0}, ""},
		{tar.Header{Typeflag: tar.TypeChar, Name: "dev", Devmajor: 1, Devminor: 3, ModTime: t0}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: strings.Repeat("p/", 60) + "file", Size: 3, ModTime: t0}, "abc"},
	})
	write("pax", []entry{
		{tar.Header{Typeflag: tar.TypeReg, Name: strings.Repeat("long", 40), Size: 4, ModTime: mt(1500000000, 123456789), Format: tar.FormatPAX}, "data"},
		{tar.Header{Typeflag: tar.TypeReg, Name: "ünïcode", Uname: "ŭser", Size: 0, ModTime: t0}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "recs", PAXRecords: map[string]string{"comment": "hi", "SCHILY.xattr.user.k": "v", "mtime": "1500000000.5"}, ModTime: t0}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "big-uid", Uid: 1 << 30, Size: 1, ModTime: t0}, "x"},
		{tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "global", PAXRecords: map[string]string{"path": "glob"}}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "times", AccessTime: mt(1600000000, 5), ChangeTime: mt(1600000001, 0), ModTime: t0, Format: tar.FormatPAX}, ""},
	})
	write("gnu", []entry{
		{tar.Header{Typeflag: tar.TypeReg, Name: strings.Repeat("gnu", 50), Linkname: "", Size: 2, ModTime: t0, Format: tar.FormatGNU}, "ok"},
		{tar.Header{Typeflag: tar.TypeSymlink, Name: "l", Linkname: strings.Repeat("t", 120), ModTime: t0, Format: tar.FormatGNU}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "neg", ModTime: mt(-1000, 0), Format: tar.FormatGNU}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "times", AccessTime: mt(1600000000, 0), ChangeTime: mt(1600000001, 0), ModTime: t0, Format: tar.FormatGNU}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "huge", Size: 1 << 34, ModTime: t0, Format: tar.FormatGNU}, ""},
	})
	write("v7ish", []entry{
		{tar.Header{Typeflag: tar.TypeReg, Name: "plain", Size: 600, ModTime: t0}, strings.Repeat("0123456789", 60)},
		{tar.Header{Typeflag: tar.TypeLink, Name: "hard", Linkname: "plain", ModTime: t0}, ""},
	})
	// Errors.
	write("errors", []entry{
		{tar.Header{Typeflag: tar.TypeReg, Name: strings.Repeat("x", 300), Format: tar.FormatUSTAR}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "toolong", Size: 2}, "abc"},
		{tar.Header{Typeflag: tar.TypeReg, Name: "dir/", Size: 0}, ""},
		{tar.Header{Typeflag: tar.TypeXHeader, Name: "x"}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "nul\x00name", Format: tar.FormatPAX}, ""},
		{tar.Header{Typeflag: tar.TypeDir, Name: "d", Size: 10}, "abc"},
		{tar.Header{Typeflag: tar.TypeReg, Name: "neg", Size: -1}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "fmt", Uid: 1 << 30, Format: tar.FormatUSTAR}, ""},
		{tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "g", Size: 3}, ""},
		{tar.Header{Typeflag: tar.TypeReg, Name: "short", Size: 10}, "abc"},
		{tar.Header{Typeflag: tar.TypeReg, Name: "after", Size: 1}, "z"},
	})
	// Flush, write after close, a failing writer.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	h := tar.Header{Name: "f", Size: 3, Mode: 0o600, ModTime: t0}
	fmt.Println("flush early:", describe(tw.WriteHeader(&h)), describe(tw.Flush()))
	tw.Write([]byte("abc"))
	fmt.Println("flush:", describe(tw.Flush()), buf.Len())
	fmt.Println("close:", describe(tw.Close()), describe(tw.Close()), buf.Len())
	n, err := tw.Write([]byte("x"))
	fmt.Println("write after close:", n, describe(err), describe(tw.WriteHeader(&h)), describe(tw.Flush()))
	for _, lim := range []int{0, 100, 512, 1000, 1536} {
		fw := &failWriter{n: lim}
		tw := tar.NewWriter(fw)
		h := tar.Header{Name: "f", Size: 600, ModTime: t0}
		e1 := tw.WriteHeader(&h)
		n, e2 := tw.Write(bytes.Repeat([]byte("q"), 600))
		e3 := tw.Close()
		fmt.Println("fail", lim, describe(e1), n, describe(e2), describe(e3))
	}
}

func fileInfo() {
	fsys := fstest.MapFS{
		"a.txt":       {Data: []byte("alpha"), Mode: 0o644, ModTime: time.Unix(1500000000, 0)},
		"sub/b.txt":   {Data: []byte("bravo!"), Mode: 0o600, ModTime: time.Unix(1500000100, 0)},
		"sub/c/d.txt": {Data: []byte(""), Mode: 0o640, ModTime: time.Unix(1500000200, 0)},
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	err := tw.AddFS(fsys)
	fmt.Println("addfs:", describe(err), describe(tw.Close()), buf.Len())
	readAll("addfs", buf.Bytes(), 512)

	info, err := fs.Stat(fsys, "sub/b.txt")
	if err != nil {
		fmt.Println(err)
		return
	}
	h, err := tar.FileInfoHeader(info, "")
	fmt.Println("fileinfoheader:", describe(err), headerStr(h))
	h2 := tar.Header{Name: "x/y.txt", Mode: 0o4755, Size: 10, ModTime: time.Unix(1500000000, 0), Typeflag: tar.TypeReg}
	fi := h2.FileInfo()
	fmt.Println("fileinfo:", fi.Name(), fi.Size(), fi.Mode(), fi.ModTime().Unix(), fi.IsDir())
	h3 := tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0o755}
	fmt.Println("fileinfo dir:", h3.FileInfo().Name(), h3.FileInfo().Mode(), h3.FileInfo().IsDir())
	h4, err := tar.FileInfoHeader(h2.FileInfo(), "")
	fmt.Println("roundtrip:", describe(err), headerStr(h4))
	fmt.Println("formats:", tar.FormatUnknown, tar.FormatUSTAR, tar.FormatPAX, tar.FormatGNU, tar.FormatPAX|tar.FormatGNU)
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
		} else if strings.HasSuffix(name, ".bz2") {
			var src io.Reader = bytes.NewReader(data)
			d, err := io.ReadAll(bzip2.NewReader(src))
			if err != nil {
				fmt.Println(name, "bzip2:", err)
				continue
			}
			data = d
		} else if !strings.HasSuffix(name, ".tar") {
			continue
		}
		readAll(name, data, 4096)
	}
}

func damaged() {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	h1 := tar.Header{Name: "one", Size: 700, ModTime: time.Unix(1500000000, 0), PAXRecords: map[string]string{"comment": "c"}}
	tw.WriteHeader(&h1)
	tw.Write(bytes.Repeat([]byte("1"), 700))
	h2 := tar.Header{Name: "two", Size: 3, ModTime: time.Unix(1500000000, 0)}
	tw.WriteHeader(&h2)
	tw.Write([]byte("two"))
	tw.Close()
	good := buf.Bytes()
	// Truncations at each block edge and inside blocks.
	for _, n := range []int{0, 1, 100, 511, 512, 513, 1023, 1024, 1500, 1536, 2047, 2048, 2560, 3072, 3584, len(good) - 512, len(good) - 1} {
		readAll(fmt.Sprintf("trunc%d", n), good[:n], 300)
	}
	// Corrupt bytes in each header field.
	for _, off := range []int{0, 100, 124, 130, 148, 156, 257, 345, 512, 600, 1024 + 124, 1024 + 148, 2048 + 124} {
		bad := append([]byte{}, good...)
		bad[off] ^= 0x55
		readAll(fmt.Sprintf("flip%d", off), bad, 300)
	}
}

func main() {
	writers()
	fileInfo()
	damaged()
	if len(os.Args) > 1 {
		testdata(os.Args[1])
	}
}
`

const tarFuzzProg = `package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"sort"
	"strings"
)

func tarKeys(m map[string]string) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var sb strings.Builder
	for _, k := range ks {
		fmt.Fprintf(&sb, "%q=%q;", k, m[k])
	}
	return sb.String()
}

// tarAnswer lists an archive: data[0] picks the read size, the rest is
// the archive; each header, the crc of its contents and the errors.
func tarAnswer(data []byte) string {
	size := int(data[0])*7 + 1
	var src io.Reader = bytes.NewReader(data[1:])
	tr := tar.NewReader(src)
	buf := make([]byte, size)
	var sb strings.Builder
	budget := 1 << 18 // bytes read in all (holes of sparse files count)
	for i := 0; i < 64; i++ {
		h, err := tr.Next()
		if err != nil {
			fmt.Fprintf(&sb, "next %v", err)
			if h != nil {
				fmt.Fprintf(&sb, " %q", h.Name)
			}
			sb.WriteString("\n")
			break
		}
		fmt.Fprintf(&sb, "%d %q %q %d %o %d %d %q %q %d.%d %d.%d %d.%d %d %d %v [%s] [%s]\n",
			h.Typeflag, h.Name, h.Linkname, h.Size, h.Mode, h.Uid, h.Gid, h.Uname, h.Gname,
			h.ModTime.Unix(), h.ModTime.Nanosecond(), h.AccessTime.Unix(), h.AccessTime.Nanosecond(),
			h.ChangeTime.Unix(), h.ChangeTime.Nanosecond(), h.Devmajor, h.Devminor, h.Format,
			tarKeys(h.PAXRecords), tarKeys(h.Xattrs))
		crc := crc32.NewIEEE()
		n := 0
		for budget > 0 {
			k, err := tr.Read(buf)
			crc.Write(buf[:k])
			n += k
			budget -= k + 64 // each call counts too
			if err != nil {
				if err != io.EOF {
					fmt.Fprintf(&sb, "read %v\n", err)
				}
				break
			}
		}
		fmt.Fprintf(&sb, "data %d %08x\n", n, crc.Sum32())
	}
	return sb.String()
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		line := sc.Text()
		data, err := hex.DecodeString(line)
		if err != nil || len(data) < 1 {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		fmt.Print(tarAnswer(data))
		fmt.Println(".")
	}
}
`

// FuzzTar: archive/tar reads arbitrary bytes to Go's headers, contents
// and errors (M71 T6); the first byte picks the read size. Run with go
// test ./internal/driver -run '^$' -fuzz FuzzTar.
func FuzzTar(f *testing.F) {
	t0 := time.Unix(1500000000, 0)
	hdrs := []tar.Header{
		{Name: "a.txt", Mode: 0o644, Size: 5, ModTime: t0, Format: tar.FormatUSTAR},
		{Name: strings.Repeat("long", 40), Size: 5, ModTime: time.Unix(1500000000, 5), PAXRecords: map[string]string{"comment": "c"}, Format: tar.FormatPAX},
		{Name: strings.Repeat("gnu", 50), Size: 5, ModTime: t0, Format: tar.FormatGNU},
		{Typeflag: tar.TypeSymlink, Name: "l", Linkname: "a.txt", ModTime: t0},
	}
	for i, h := range hdrs {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		tw.WriteHeader(&h)
		if h.Size > 0 {
			tw.Write([]byte("hello"))
		}
		tw.Close()
		f.Add(append([]byte{byte(i * 50)}, buf.Bytes()...))
	}
	for _, name := range []string{"sparse-formats.tar", "pax-records.tar", "star.tar", "v7.tar", "gnu-incremental.tar", "pax-multi-hdrs.tar"} {
		data, err := readTarTestdata(name)
		if err == nil && len(data) <= 16384 {
			f.Add(append([]byte{3}, data...))
		}
	}
	c := startCoproc(f, "tar", tarFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 1 || len(data) > 16384 {
			return
		}
		got := c.ask(t, fmt.Sprintf("%x", data))
		if want := goTarAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// readTarTestdata reads a file of Go's archive/tar testdata.
func readTarTestdata(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(runtime.GOROOT(), "src", "archive", "tar", "testdata", name))
}

// The coproc's answer in Go.

func goTarKeys(m map[string]string) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var sb strings.Builder
	for _, k := range ks {
		fmt.Fprintf(&sb, "%q=%q;", k, m[k])
	}
	return sb.String()
}

// goTarAnswer lists an archive: data[0] picks the read size, the rest is
// the archive; each header, the crc of its contents and the errors.
func goTarAnswer(data []byte) string {
	size := int(data[0])*7 + 1
	var src io.Reader = bytes.NewReader(data[1:])
	tr := tar.NewReader(src)
	buf := make([]byte, size)
	var sb strings.Builder
	budget := 1 << 18 // bytes read in all (holes of sparse files count)
	for i := 0; i < 64; i++ {
		h, err := tr.Next()
		if err != nil {
			fmt.Fprintf(&sb, "next %v", err)
			if h != nil {
				fmt.Fprintf(&sb, " %q", h.Name)
			}
			sb.WriteString("\n")
			break
		}
		fmt.Fprintf(&sb, "%d %q %q %d %o %d %d %q %q %d.%d %d.%d %d.%d %d %d %v [%s] [%s]\n",
			h.Typeflag, h.Name, h.Linkname, h.Size, h.Mode, h.Uid, h.Gid, h.Uname, h.Gname,
			h.ModTime.Unix(), h.ModTime.Nanosecond(), h.AccessTime.Unix(), h.AccessTime.Nanosecond(),
			h.ChangeTime.Unix(), h.ChangeTime.Nanosecond(), h.Devmajor, h.Devminor, h.Format,
			goTarKeys(h.PAXRecords), goTarKeys(h.Xattrs))
		crc := crc32.NewIEEE()
		n := 0
		for budget > 0 {
			k, err := tr.Read(buf)
			crc.Write(buf[:k])
			n += k
			budget -= k + 64 // each call counts too
			if err != nil {
				if err != io.EOF {
					fmt.Fprintf(&sb, "read %v\n", err)
				}
				break
			}
		}
		fmt.Fprintf(&sb, "data %d %08x\n", n, crc.Sum32())
	}
	return sb.String()
}
