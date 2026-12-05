package driver_test

import "testing"

// TestStdDifferentialMissing: the functions M41 T7 adds to packages GBC
// already had, compared with Go: math.Modf and math.Pow10 (edge
// values), io.ReadFull and io.ReadAtLeast (short reads, EOF and
// ErrUnexpectedEOF, a too-small buffer), runtime.GOOS and GOARCH,
// strings.Reader (every method) and strings.Replacer (Go's special
// cases: one pair, byte pairs, byte-to-string pairs, the generic case
// with overlapping and empty old strings).
func TestStdDifferentialMissing(t *testing.T) {
	src := `package main

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"strings"
)

// chunky returns at most 3 bytes per Read.
type chunky struct {
	r *strings.Reader
}

func (c *chunky) Read(p []byte) (int, error) {
	if len(p) > 3 {
		p = p[:3]
	}
	return c.r.Read(p)
}

func main() {
	for _, f := range []float64{0, -0.0, 1.5, -1.5, 2, -2.75, 1e300, -1e-300, 123456.789, math.Inf(1), math.Inf(-1), math.NaN(), 4503599627370497.5} {
		i, fr := math.Modf(f)
		fmt.Println(f, i, fr, math.Signbit(i), math.Signbit(fr))
	}
	for _, n := range []int{-400, -324, -323, -320, -300, -32, -31, -1, 0, 1, 22, 23, 31, 32, 100, 255, 300, 308, 309, 1000} {
		fmt.Println(n, math.Pow10(n))
	}

	for _, size := range []int{0, 1, 4, 10, 11, 12, 30} {
		buf := make([]byte, size)
		n, err := io.ReadFull(&chunky{strings.NewReader("hello, world")}, buf)
		fmt.Println(size, n, err, string(buf[:n]))
		for _, min := range []int{0, 1, 5, 12, 13} {
			n, err := io.ReadAtLeast(&chunky{strings.NewReader("hello, world")}, buf, min)
			fmt.Println(" ", min, n, err)
		}
	}
	fmt.Println(runtime.GOOS, runtime.GOARCH)

	r := strings.NewReader("héllo, wörld")
	fmt.Println(r.Len(), r.Size())
	p := make([]byte, 4)
	n, err := r.Read(p)
	fmt.Println(n, err, p[:n], r.Len())
	c, size, err := r.ReadRune()
	fmt.Println(c, size, err, r.UnreadRune(), r.UnreadRune())
	b, err := r.ReadByte()
	fmt.Println(b, err, r.UnreadByte())
	off, err := r.Seek(-3, io.SeekEnd)
	fmt.Println(off, err)
	rest, err := io.ReadAll(r)
	fmt.Println(string(rest), err, r.Len())
	n, err = r.Read(p)
	fmt.Println(n, err)
	n, err = r.ReadAt(p, 3)
	fmt.Println(n, err, p[:n])
	n, err = r.ReadAt(p, 12)
	fmt.Println(n, err, p[:n])
	n, err = r.ReadAt(p, 100)
	fmt.Println(n, err)
	_, err = r.ReadAt(p, -1)
	fmt.Println(err)
	_, err = r.Seek(-100, io.SeekCurrent)
	fmt.Println(err)
	_, err = r.Seek(0, 7)
	fmt.Println(err)
	r.Reset("again")
	var out bytes.Buffer
	m, err := r.WriteTo(&out)
	fmt.Println(m, err, out.String(), r.Len())
	r.Reset("x")
	m2, err := io.Copy(os.Stdout, r)
	fmt.Println(m2, err)
	var z strings.Reader
	fmt.Println(z.Len(), z.Size())
	_, err = z.ReadByte()
	fmt.Println(err, z.UnreadRune())

	reps := [][]string{
		{},
		{"a", "1"},
		{"aaa", "3", "aa", "2", "a", "1"},
		{"a", "1", "aa", "2", "aaa", "3"},
		{"&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#39;"},
		{"a", "A", "b", "B", "a", "X"},
		{"a", "", "b", ""},
		{"", "X"},
		{"", "X", "o", "O"},
		{"o", "O", "", "X"},
		{"hello", "HELLO", "world", "WORLD"},
		{"abc", "x", "bcd", "y"},
		{"Go", "GBC"},
		{"xx", "x"},
		{"é", "e", "ö", "o"},
		{"a", "b", "b", "a"},
	}
	inputs := []string{"", "a", "aaaa", "aaaaa", "hello world", "<a href='x'>&</a>", "abcd abcd", "Go Go Gopher", "xxxxx", "héllo wörld", "banana", "oo"}
	for i := range reps {
		rp := strings.NewReplacer(reps[i]...)
		for _, in := range inputs {
			fmt.Printf("%q %q -> %q\n", reps[i], in, rp.Replace(in))
		}
		var sb bytes.Buffer
		n, err := rp.WriteString(&sb, "a banana and a <b>")
		fmt.Println(n, err, sb.String())
	}
	defer func() { fmt.Println("recovered:", recover()) }()
	strings.NewReplacer("a")
}
`
	goDiffRun(t, src)
}
