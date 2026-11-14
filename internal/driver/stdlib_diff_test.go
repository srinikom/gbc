package driver

import (
	"bytes"
	"fmt"
	"math/rand"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Differential tests of the GBC standard library (docs/design/0014-stdlib.md):
// a generated GBC program applies the library functions to edge cases and
// seeded random inputs; every output line is compared with the same
// functions run by Go here.

// diffRun compiles and runs a GBC program (with the leak check) and
// compares its output with want line by line.
func diffRun(t *testing.T, src, want string) {
	t.Helper()
	res := CompileSource("diff.go", []byte(src))
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(res.C, exe, BuildOptions{LeakCheck: true, Opt: "-O1"}); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(exe)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\nstderr:\n%s", err, stderr.String())
	}
	got, exp := strings.Split(stdout.String(), "\n"), strings.Split(want, "\n")
	bad := 0
	for i := 0; i < len(got) || i < len(exp); i++ {
		var g, w string
		if i < len(got) {
			g = got[i]
		}
		if i < len(exp) {
			w = exp[i]
		}
		if g != w {
			t.Errorf("line %d:\n  gbc: %s\n  go:  %s", i+1, g, w)
			if bad++; bad > 10 {
				t.Fatal("too many differences")
			}
		}
	}
}

// diffStrings returns edge-case strings plus n seeded random ones built
// from pieces that exercise ASCII, multi-byte, case folding, white space
// and invalid UTF-8.
func diffStrings(n int, seed int64) []string {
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
	return out
}

func goList(xs []string) string {
	var b strings.Builder
	for _, x := range xs {
		b.WriteString("\t\t" + strconv.Quote(x) + ",\n")
	}
	return b.String()
}

func TestStdDifferentialStrings(t *testing.T) {
	ins := diffStrings(250, 1)
	seps := []string{"", "a", "b", "ab", " ", ",", "é", "\xff", "\xe2\x82", "ß", "aa", "Σ", "k", "-a", "A", "🌍", "a\xff", "\t "}
	src := `package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func main() {
	in := []string{
` + goList(ins) + `	}
	seps := []string{
` + goList(seps) + `	}
	for i := range in {
		a := &in[i]
		fmt.Printf("%q|%q|%q|%q|%q\n", strings.ToUpper(a), strings.ToLower(a), strings.ToTitle(a), strings.TrimSpace(a), strings.Fields(a))
		r, n := utf8.DecodeRuneInString(a)
		r2, n2 := utf8.DecodeLastRuneInString(a)
		fmt.Println(utf8.RuneCountInString(a), utf8.ValidString(a), r, n, r2, n2, utf8.FullRuneInString(a), strings.IndexRune(a, 'é'), strings.IndexRune(a, utf8.RuneError), strings.IndexByte(a, 'a'), strings.LastIndexByte(a, 'a'))
		for j := range seps {
			b := &seps[j]
			fmt.Println(strings.Index(a, b), strings.LastIndex(a, b), strings.Count(a, b), strings.Contains(a, b), strings.HasPrefix(a, b), strings.HasSuffix(a, b), strings.IndexAny(a, b), strings.LastIndexAny(a, b), strings.EqualFold(a, b), strings.Compare(a, b))
			fmt.Printf("%q|%q|%q|%q|%q|%q|%q\n", strings.Split(a, b), strings.SplitAfterN(a, b, 2), strings.Trim(a, b), strings.TrimLeft(a, b), strings.TrimRight(a, b), strings.Replace(a, b, &"<>", -1), strings.Replace(a, b, &"", 2))
			before, after, found := strings.Cut(a, b)
			fmt.Printf("%q|%q|%v|%q|%q\n", before, after, found, strings.TrimPrefix(a, b), strings.TrimSuffix(a, b))
		}
	}
}
`
	var w strings.Builder
	for _, a := range ins {
		fmt.Fprintf(&w, "%q|%q|%q|%q|%q\n", strings.ToUpper(a), strings.ToLower(a), strings.ToTitle(a), strings.TrimSpace(a), strings.Fields(a))
		r, n := utf8.DecodeRuneInString(a)
		r2, n2 := utf8.DecodeLastRuneInString(a)
		fmt.Fprintln(&w, utf8.RuneCountInString(a), utf8.ValidString(a), r, n, r2, n2, utf8.FullRuneInString(a), strings.IndexRune(a, 'é'), strings.IndexRune(a, utf8.RuneError), strings.IndexByte(a, 'a'), strings.LastIndexByte(a, 'a'))
		for _, b := range seps {
			fmt.Fprintln(&w, strings.Index(a, b), strings.LastIndex(a, b), strings.Count(a, b), strings.Contains(a, b), strings.HasPrefix(a, b), strings.HasSuffix(a, b), strings.IndexAny(a, b), strings.LastIndexAny(a, b), strings.EqualFold(a, b), strings.Compare(a, b))
			fmt.Fprintf(&w, "%q|%q|%q|%q|%q|%q|%q\n", strings.Split(a, b), strings.SplitAfterN(a, b, 2), strings.Trim(a, b), strings.TrimLeft(a, b), strings.TrimRight(a, b), strings.Replace(a, b, "<>", -1), strings.Replace(a, b, "", 2))
			before, after, found := strings.Cut(a, b)
			fmt.Fprintf(&w, "%q|%q|%v|%q|%q\n", before, after, found, strings.TrimPrefix(a, b), strings.TrimSuffix(a, b))
		}
	}
	diffRun(t, src, w.String())
}
