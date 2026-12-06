package driver_test

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// Differential tests of the standard-library packages written in Go
// (M41, docs/design/0037-utility-packages.md amendment): one Go program
// is compiled by gbc (Go-source mode, as gbc build does) and run with
// the leak check, and run by go run; the outputs must be equal line by
// line. Unlike stdlib_diff_test.go the program is the oracle's input
// as written, so the same source runs through Go's real package.

// goDiffRun compiles src (a package main in Go) with gbc and go, runs
// both with args and compares their standard output.
func goDiffRun(t *testing.T, src string, args ...string) {
	t.Helper()
	goDiffRunStderr(t, src, false, args...)
}

// goDiffRunStderr is goDiffRun that, with stderr set, also compares the
// standard error streams (compared separately: the interleaving of the
// two streams is not part of the comparison).
func goDiffRunStderr(t *testing.T, src string, stderr bool, args ...string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if d := os.Getenv("GBC_DIFF_DUMP"); d != "" {
		os.WriteFile(filepath.Join(d, strings.ReplaceAll(t.Name(), "/", "_")+".go"), []byte(src), 0o644)
	}
	res := compileFixture([]string{file}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors (%s input):\n%s", res.Lang, res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	// GBC_SANITIZE=1: ASan+UBSan; =thread: ThreadSanitizer (run with
	// ASLR disabled, as the tsan target does)
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	tsan := os.Getenv("GBC_SANITIZE") == "thread"
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: sanitize, TSan: tsan}); err != nil {
		t.Fatal(err)
	}
	got, gotErr := runProgErr(t, exe, dir, args)
	goExe := filepath.Join(dir, "goprog")
	build := exec.Command("go", "build", "-o", goExe, file)
	build.Dir = dir
	build.Env = append(os.Environ(), "GO111MODULE=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	want, wantErr := runProgErr(t, goExe, dir, args)
	if want == "" {
		t.Fatal("the program printed nothing")
	}
	if stderr {
		got += "\n--- stderr\n" + gotErr
		want += "\n--- stderr\n" + wantErr
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	bad := 0
	for i := 0; i < len(g) || i < len(w); i++ {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			t.Errorf("line %d:\n  gbc: %s\n  go:  %s", i+1, a, b)
			if bad++; bad > 10 {
				t.Fatal("too many differences")
			}
		}
	}
}

func runProg(t *testing.T, exe, dir string, args []string) string {
	t.Helper()
	out, _ := runProgErr(t, exe, dir, args)
	return out
}

// runProgErr runs exe and returns its standard output and error.
func runProgErr(t *testing.T, exe, dir string, args []string) (string, string) {
	t.Helper()
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s: %v\nstderr:\n%s", filepath.Base(exe), err, stderr.String())
	}
	return stdout.String(), stderr.String()
}

// goStrings returns edge-case strings plus n seeded random ones (ASCII,
// multi-byte, case folding, white space and invalid UTF-8), as a Go
// composite literal body.
func goStrings(n int, seed int64) string {
	out := []string{"", " ", "a", "abc", "Hello, World", "héllo wörld", "\xff", "a\xffb", "\xe2\x82",
		"\xed\xa0\x80", "\xc0\x80", "\xf4\x90\x80\x80", "\xef\xbf\xbd", "ǅ", "ß", "İı", "σΣς", "\u212a", "  \t\n x  y\u00a0z\u2003 ",
		"aaa", "aaaa", "abab", "a,b,,c", "--a--", "ⅷ", "🌍🌍", "\x00\x01", "\u0085x\u0085"}
	pieces := []string{"a", "b", "A", " ", "\t", "é", "É", "世", "\xff", "\xe2", "\x80", "ß", "Σ", "σ", "ς", "K", "k", "\u212a", "-", ",", "\u2003", "🌍", "ab", "aa"}
	r := rand.New(rand.NewSource(seed))
	for i := 0; i < n; i++ {
		var b strings.Builder
		for k := r.Intn(12); k > 0; k-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		out = append(out, b.String())
	}
	var b strings.Builder
	for _, x := range out {
		fmt.Fprintf(&b, "\t%s,\n", strconv.Quote(x))
	}
	return b.String()
}

// TestStdDifferentialBytes: package bytes (M41 T1) against Go's on the
// strings corpus: every function, the Buffer and the Reader.
func TestStdDifferentialBytes(t *testing.T) {
	src := `package main

import (
	"bytes"
	"fmt"
	"io"
	"unicode"
)

var in = []string{
` + goStrings(120, 1) + `}

var seps = []string{"", "a", "b", "ab", " ", ",", "é", "\xff", "\xe2\x82", "ß", "aa", "Σ", "k", "-a", "A", "🌍", "a\xff", "\t "}

func isVowel(r rune) bool { return r == 'a' || r == 'e' || r == 'é' || r == 0xFFFD }

func main() {
	for _, x := range in {
		a := []byte(x)
		fmt.Printf("%q|%q|%q|%q|%q|%q\n", bytes.ToUpper(a), bytes.ToLower(a), bytes.ToTitle(a), bytes.TrimSpace(a), bytes.Fields(a), bytes.Runes(a))
		fmt.Printf("%q|%q|%q|%q\n", bytes.ToValidUTF8(a, []byte("?")), bytes.Repeat(a, 2), bytes.Map(unicode.ToUpper, a), bytes.FieldsFunc(a, isVowel))
		fmt.Println(bytes.IndexRune(a, 'é'), bytes.IndexRune(a, 0xFFFD), bytes.IndexRune(a, -1), bytes.IndexByte(a, 'a'), bytes.LastIndexByte(a, 'a'), bytes.IndexFunc(a, isVowel), bytes.LastIndexFunc(a, isVowel), bytes.ContainsRune(a, 'ß'), bytes.ContainsFunc(a, unicode.IsUpper))
		fmt.Printf("%q|%q|%q\n", bytes.TrimFunc(a, isVowel), bytes.TrimLeftFunc(a, isVowel), bytes.TrimRightFunc(a, isVowel))
		for _, y := range seps {
			b := []byte(y)
			fmt.Println(bytes.Index(a, b), bytes.LastIndex(a, b), bytes.Count(a, b), bytes.Contains(a, b), bytes.HasPrefix(a, b), bytes.HasSuffix(a, b), bytes.IndexAny(a, y), bytes.LastIndexAny(a, y), bytes.ContainsAny(a, y), bytes.EqualFold(a, b), bytes.Compare(a, b), bytes.Equal(a, b))
			fmt.Printf("%q|%q|%q|%q|%q|%q\n", bytes.Split(a, b), bytes.SplitN(a, b, 2), bytes.SplitAfter(a, b), bytes.SplitAfterN(a, b, 3), bytes.Trim(a, y), bytes.TrimLeft(a, y))
			fmt.Printf("%q|%q|%q|%q\n", bytes.TrimRight(a, y), bytes.Replace(a, b, []byte("<>"), -1), bytes.Replace(a, b, []byte{}, 2), bytes.ReplaceAll(a, b, []byte("_")))
			before, after, found := bytes.Cut(a, b)
			p, okp := bytes.CutPrefix(a, b)
			s, oks := bytes.CutSuffix(a, b)
			fmt.Printf("%q|%q|%v|%q|%q|%q|%v|%q|%v\n", before, after, found, bytes.TrimPrefix(a, b), bytes.TrimSuffix(a, b), p, okp, s, oks)
			fmt.Printf("%q\n", bytes.Join([][]byte{bytes.Clone(a), bytes.Clone(b), bytes.Clone(a)}, b))
		}
	}
	buffers()
	readers()
}

func buffers() {
	var b bytes.Buffer
	for i, x := range in {
		switch i % 5 {
		case 0:
			b.WriteString(x)
		case 1:
			b.Write([]byte(x))
		case 2:
			for _, r := range x {
				b.WriteRune(r)
			}
		case 3:
			fmt.Fprintf(&b, "<%d:%s>", i, x)
		case 4:
			b.WriteByte(byte(i))
		}
		switch i % 7 {
		case 0:
			r, n, err := b.ReadRune()
			fmt.Println(r, n, err, b.UnreadRune(), b.UnreadRune())
		case 1:
			line, err := b.ReadString(',')
			fmt.Printf("%q %v %v\n", line, err, b.UnreadByte())
		case 2:
			p := make([]byte, 7)
			n, err := b.Read(p)
			fmt.Printf("%q %d %v\n", p[:n], n, err)
		case 3:
			fmt.Printf("%q\n", b.Next(3))
		case 4:
			c, err := b.ReadByte()
			fmt.Println(c, err)
		case 5:
			line, err := b.ReadBytes('a')
			fmt.Printf("%q %v\n", line, err)
		case 6:
			if b.Len() > 4 {
				b.Truncate(b.Len() - 2)
			}
		}
		fmt.Printf("%d %q %q\n", b.Len(), b.String(), b.Bytes())
	}
	b.Grow(100)
	b.Reset()
	fmt.Println(b.Len(), b.String() == "")
	nb := bytes.NewBufferString("one\ntwo\nthree")
	for {
		line, err := nb.ReadString('\n')
		fmt.Printf("%q %v\n", line, err)
		if err != nil {
			break
		}
	}
	all, err := io.ReadAll(bytes.NewBuffer([]byte("read all of it")))
	fmt.Printf("%q %v\n", all, err)
}

func readers() {
	r := bytes.NewReader([]byte("héllo, wörld"))
	fmt.Println(r.Len(), r.Size())
	p := make([]byte, 4)
	n, err := r.Read(p)
	fmt.Printf("%q %d %v %d\n", p[:n], n, err, r.Len())
	ch, size, err := r.ReadRune()
	fmt.Println(ch, size, err, r.UnreadRune(), r.UnreadRune())
	c, err := r.ReadByte()
	fmt.Println(c, err, r.UnreadByte())
	pos, err := r.Seek(-3, io.SeekEnd)
	fmt.Println(pos, err)
	rest, err := io.ReadAll(r)
	fmt.Printf("%q %v\n", rest, err)
	n, err = r.Read(p)
	fmt.Println(n, err)
	_, err = r.Seek(-1, io.SeekStart)
	fmt.Println(err)
	n, err = r.ReadAt(p, 2)
	fmt.Printf("%q %d %v\n", p[:n], n, err)
	n, err = r.ReadAt(p, 12)
	fmt.Printf("%q %d %v\n", p[:n], n, err)
	r.Reset([]byte("again"))
	rest, err = io.ReadAll(r)
	fmt.Printf("%q %v\n", rest, err)
	var out bytes.Buffer
	n64, err := io.Copy(&out, bytes.NewReader([]byte("copied through io.Copy")))
	fmt.Printf("%d %v %q\n", n64, err, out.String())
}
`
	goDiffRun(t, src)
}
