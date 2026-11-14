package driver

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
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
	if d := os.Getenv("GBC_DIFF_DUMP"); d != "" {
		os.WriteFile(filepath.Join(d, t.Name()+".go"), []byte(src), 0o644)
	}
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

func TestStdDifferentialStrconv(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	nums := []string{"", "0", "-0", "+0", "1", "-1", "+", "-", "42", "4x2", "007", "0x1F", "0X1f", "0b101", "0o17", "0_1", "1_000", "1__0", "_1", "1_",
		"0x_1F", "0x", "9223372036854775807", "9223372036854775808", "-9223372036854775808", "-9223372036854775809", "18446744073709551615",
		"18446744073709551616", "255", "256", "-128", "-129", "zz", "ZZ", "1e10", "1.5", ".5", "5.", ".", "1e", "1e+", "1e-5", "1E5", "0x1p-2",
		"0x1.8p1", "0x1.8", "0x.8p0", "1p2", "inf", "+Inf", "-infinity", "INFINITY", "infin", "nan", "NaN", "+nan", "1e400", "-1e400", "1e-400",
		"4.9e-324", "2.2250738585072014e-308", "1.7976931348623157e308", "1.7976931348623159e308", "3.4028235e38", "3.4028236e38", "0.1", "123456789012345678901234567890",
		" 1", "1 ", "true", "TRUE", "True", "tRUE", "t", "F", "maybe"}
	pieces := []string{"0", "1", "7", "9", "-", "+", "_", "x", "e", ".", "p", "a", "f", "Z", "b", "o", "inf", "nan"}
	for i := 0; i < 300; i++ {
		var b strings.Builder
		for k := 1 + r.Intn(8); k > 0; k-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		nums = append(nums, b.String())
	}
	quoted := []string{`""`, `"abc"`, `"a\tb"`, `"☺"`, `"\U0001F30D"`, `"\xff"`, `"\377"`, `"\400"`, `"\ud800"`, `"\q"`, `"a"b"`, "\"a\nb\"", `"\'"`,
		`'a'`, `'ab'`, `''`, `'\''`, `'\"'`, `'\x41'`, `'☺'`, "`raw\\n`", "`a\rb`", "`a`b`", `"unterminated`, `x`, `"`, "\"\xff\"", `'☺'`}
	var fbits []uint64
	for _, f := range []float64{0, 1, -1, 0.1, 1.0 / 3, 1e21, 1e20, 123456, 1234567, 1e-5, 1e-4, 5e-324, 1.7976931348623157e308, 100, 0.5, 2.5, 3.4028235e38, 1e23} {
		fbits = append(fbits, math.Float64bits(f), math.Float64bits(-f))
	}
	for i := 0; i < 150; i++ {
		fbits = append(fbits, r.Uint64())
		fbits = append(fbits, math.Float64bits(float64(r.Intn(100000))/float64(1+r.Intn(1000))))
	}
	var ints []int64
	for i := 0; i < 100; i++ {
		ints = append(ints, r.Int63()>>uint(r.Intn(63))*int64(1-2*r.Intn(2)))
	}
	ints = append(ints, 0, -1, math.MaxInt64, math.MinInt64)
	var fl, il strings.Builder
	for _, b := range fbits {
		fmt.Fprintf(&fl, "\t\t%d,\n", b)
	}
	for _, v := range ints {
		fmt.Fprintf(&il, "\t\t%d,\n", v)
	}
	src := `package main

import (
	"fmt"
	"math"
	"strconv"
)

func main() {
	nums := []string{
` + goList(nums) + `	}
	quoted := []string{
` + goList(quoted) + `	}
	fbits := []uint64{
` + fl.String() + `	}
	ints := []int64{
` + il.String() + `	}
	bases := []int{0, 2, 8, 10, 16, 36, 1, 37}
	sizes := []int{0, 8, 32, 64, 65}
	for i := range nums {
		s := &nums[i]
		n, err := strconv.Atoi(s)
		fmt.Println(n, err)
		for _, base := range bases {
			for _, size := range sizes {
				v, err := strconv.ParseInt(s, base, size)
				u, err2 := strconv.ParseUint(s, base, size)
				fmt.Println(v, err, u, err2)
			}
		}
		f, err := strconv.ParseFloat(s, 64)
		f32, err32 := strconv.ParseFloat(s, 32)
		b, errb := strconv.ParseBool(s)
		fmt.Println(f, err, f32, err32, b, errb, strconv.Quote(s))
	}
	for i := range quoted {
		u, err := strconv.Unquote(&quoted[i])
		fmt.Printf("%q %v\n", u, err)
	}
	fmts := []byte{'e', 'E', 'f', 'g', 'G', 'b'}
	precs := []int{-1, 0, 1, 3, 10}
	for _, bits := range fbits {
		f := math.Float64frombits(bits)
		for _, c := range fmts {
			for _, p := range precs {
				fmt.Println(strconv.FormatFloat(f, c, p, 64), strconv.FormatFloat(f, c, p, 32))
			}
		}
		fmt.Println(f)
	}
	for _, v := range ints {
		for base := 2; base <= 36; base += 7 {
			fmt.Println(strconv.FormatInt(v, base), strconv.FormatUint(uint64(v), base), strconv.Itoa(int(v)))
		}
	}
}
`
	var w strings.Builder
	bases := []int{0, 2, 8, 10, 16, 36, 1, 37}
	sizes := []int{0, 8, 32, 64, 65}
	for _, s := range nums {
		n, err := strconv.Atoi(s)
		fmt.Fprintln(&w, n, err)
		for _, base := range bases {
			for _, size := range sizes {
				v, err := strconv.ParseInt(s, base, size)
				u, err2 := strconv.ParseUint(s, base, size)
				fmt.Fprintln(&w, v, err, u, err2)
			}
		}
		f, err := strconv.ParseFloat(s, 64)
		f32, err32 := strconv.ParseFloat(s, 32)
		b, errb := strconv.ParseBool(s)
		fmt.Fprintln(&w, f, err, f32, err32, b, errb, strconv.Quote(s))
	}
	for _, q := range quoted {
		u, err := strconv.Unquote(q)
		fmt.Fprintf(&w, "%q %v\n", u, err)
	}
	for _, bits := range fbits {
		f := math.Float64frombits(bits)
		for _, c := range []byte{'e', 'E', 'f', 'g', 'G', 'b'} {
			for _, p := range []int{-1, 0, 1, 3, 10} {
				fmt.Fprintln(&w, strconv.FormatFloat(f, c, p, 64), strconv.FormatFloat(f, c, p, 32))
			}
		}
		fmt.Fprintln(&w, f)
	}
	for _, v := range ints {
		for base := 2; base <= 36; base += 7 {
			fmt.Fprintln(&w, strconv.FormatInt(v, base), strconv.FormatUint(uint64(v), base), strconv.Itoa(int(v)))
		}
	}
	diffRun(t, src, w.String())
}

func TestStdDifferentialSort(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	var ints [][]int
	var strs [][]string
	var fls [][]float64
	for i := 0; i < 60; i++ {
		n := r.Intn(40)
		if i%10 == 0 {
			n = 200 + r.Intn(300)
		}
		var a []int
		var s []string
		var f []float64
		for k := 0; k < n; k++ {
			a = append(a, r.Intn(50)-25)
			s = append(s, diffStrings(0, 0)[r.Intn(28)])
			switch r.Intn(10) {
			case 0:
				f = append(f, math.NaN())
			case 1:
				f = append(f, math.Inf(1-2*r.Intn(2)))
			default:
				f = append(f, float64(r.Intn(40)-20)/4)
			}
		}
		ints, strs, fls = append(ints, a), append(strs, s), append(fls, f)
	}
	var src strings.Builder
	src.WriteString("package main\n\nimport (\n\t\"fmt\"\n\t\"math\"\n\t\"slices\"\n\t\"sort\"\n)\n\nvar _ = math.Pi\n\n")
	var w strings.Builder
	for i := range ints {
		fmt.Fprintf(&src, "func case%d() {\n\t{\n\t\ta := %#v\n\t\ts := []string{\n%s\t\t}\n\t\tf := []float64{", i, ints[i], goList(strs[i]))
		for k, v := range fls[i] {
			if k > 0 {
				src.WriteString(", ")
			}
			switch {
			case math.IsNaN(v):
				src.WriteString("math.NaN()")
			case math.IsInf(v, 1):
				src.WriteString("math.Inf(1)")
			case math.IsInf(v, -1):
				src.WriteString("math.Inf(-1)")
			default:
				fmt.Fprintf(&src, "%v", v)
			}
		}
		src.WriteString("}\n")
		src.WriteString(`		if len(a) > 0 {
			fmt.Println(slices.Max(&a), slices.Min(&a), *slices.Max(&s), *slices.Min(&s), slices.Max(&f), slices.Min(&f))
		}
		fmt.Println(slices.Index(&a, 3), slices.Contains(&s, &"a"), slices.Index(&f, 0.5), sort.IntsAreSorted(&a), slices.IsSorted(&s))
		b := clone(a)
		slices.Reverse(mut(b))
		fmt.Println(slices.Equal(&a, &b), b)
		sort.Ints(mut(a))
		slices.Sort(mut(s))
		sort.Float64s(mut(f))
		fmt.Println(a, sort.IntsAreSorted(&a), sort.SearchInts(&a, 3), sort.SearchFloat64s(&f, 0.5), sort.SearchStrings(&s, &"b"))
		fmt.Printf("%q\n", s)
		fmt.Println(f, sort.Float64sAreSorted(&f))
		for k := -26; k <= 26; k += 4 {
			i, ok := slices.BinarySearch(&a, k)
			fmt.Print(i, ok, " ")
		}
		i, ok := slices.BinarySearch(&f, math.NaN())
		j, ok2 := slices.BinarySearch(&s, &"ab")
		fmt.Println(i, ok, j, ok2)
		slices.SortFunc(mut(a), func(x, y ref[int]) int { return *y - *x })
		fmt.Println(a)
	}
}

`)
		a, s, f := slices.Clone(ints[i]), slices.Clone(strs[i]), slices.Clone(fls[i])
		if len(a) > 0 {
			fmt.Fprintln(&w, slices.Max(a), slices.Min(a), slices.Max(s), slices.Min(s), slices.Max(f), slices.Min(f))
		}
		fmt.Fprintln(&w, slices.Index(a, 3), slices.Contains(s, "a"), slices.Index(f, 0.5), sort.IntsAreSorted(a), slices.IsSorted(s))
		b := slices.Clone(a)
		slices.Reverse(b)
		fmt.Fprintln(&w, slices.Equal(a, b), b)
		sort.Ints(a)
		slices.Sort(s)
		sort.Float64s(f)
		fmt.Fprintln(&w, a, sort.IntsAreSorted(a), sort.SearchInts(a, 3), sort.SearchFloat64s(f, 0.5), sort.SearchStrings(s, "b"))
		fmt.Fprintf(&w, "%q\n", s)
		fmt.Fprintln(&w, f, sort.Float64sAreSorted(f))
		for k := -26; k <= 26; k += 4 {
			i, ok := slices.BinarySearch(a, k)
			fmt.Fprint(&w, i, ok, " ")
		}
		i, ok := slices.BinarySearch(f, math.NaN())
		j, ok2 := slices.BinarySearch(s, "ab")
		fmt.Fprintln(&w, i, ok, j, ok2)
		slices.SortFunc(a, func(x, y int) int { return y - x })
		fmt.Fprintln(&w, a)
	}
	src.WriteString("func main() {\n")
	for i := range ints {
		fmt.Fprintf(&src, "\tcase%d()\n", i)
	}
	src.WriteString("}\n")
	diffRun(t, src.String(), w.String())
}

// TestStdDifferentialIO compares bufio.Scanner tokenization (lines,
// words, runes, bytes; small token limits) on generated inputs fed in
// chunks of several sizes, and time.Duration formatting and rounding
// (docs/design/0015-stdlib-io.md).
func TestStdDifferentialIO(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	ins := []string{"", "\n", "\r\n", "a", "a\n", "a\r\n", "a\r", "\r", "\n\n", "a\n\nb", "no final newline", "x\r\ny\r\n\r\nz",
		"  lead and trail  ", "\t\v\f", "é è ü", "\xff\xfe", "a\xe2\x82", strings.Repeat("x", 25) + "\nshort\n"}
	pieces := []string{"a", "bc", " ", "  ", "\t", "\n", "\r\n", "\r", "é", "世", "\xff", "\xe2\x82", " ", " ", "\u0085", "word", strings.Repeat("y", 23)}
	for i := 0; i < 60; i++ {
		var b strings.Builder
		for k := r.Intn(14); k > 0; k-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		ins = append(ins, b.String())
	}
	steps := []int{1, 3, 4096}
	var want strings.Builder
	for _, s := range ins {
		for mode := 0; mode < 4; mode++ {
			for range steps {
				want.WriteString(goScan(s, mode, 0))
			}
		}
		want.WriteString(goScan(s, 0, 20))
		want.WriteString(goScan(s, 1, 20))
	}
	durs := []int64{0, 1, -1, 999, 1000, 1001, 999999, 1000000, 1500000, 999999999, 1e9, 1e9 + 1, 59e9, 60e9, 3599e9, 3600e9, 1<<63 - 1, -1 << 63, -1<<63 + 1}
	for i := 0; i < 80; i++ {
		d := r.Int63n(1 << uint(r.Intn(62)+1))
		if r.Intn(2) == 0 {
			d = -d
		}
		durs = append(durs, d)
	}
	ms := []int64{0, 1, 7, 1000, 1e6, 1e9, 60e9, 3600e9, -5}
	var dlist strings.Builder
	for _, d := range durs {
		dlist.WriteString(fmt.Sprintf("\t\t%d,\n", d))
		dd := time.Duration(d)
		want.WriteString(dd.String() + " " + dd.Abs().String())
		for _, m := range ms {
			want.WriteString(" " + dd.Round(time.Duration(m)).String() + "/" + dd.Truncate(time.Duration(m)).String())
		}
		want.WriteString(fmt.Sprintf(" %v %v %v\n", dd.Seconds(), dd.Minutes(), dd.Hours()))
	}
	src := `package main

import (
	"bufio"
	"fmt"
	"io"
	"time"
)

type chunky struct {
	data string
	pos  cell[int]
	step int
}

func (c ref[chunky]) Read(p mutview[byte]) (int, error) {
	pos := *c.pos.Borrow()
	if pos >= len(c.data) {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && n < c.step && pos+n < len(c.data) {
		p[n] = c.data[pos+n]
		n++
	}
	*c.pos.BorrowMut() = pos + n
	return n, nil
}

func scan(data string, step int, mode int, max int) {
	r := chunky{data: data, step: step}
	sc := bufio.NewScanner(&r)
	switch mode {
	case 1:
		sc.Split(bufio.ScanWords)
	case 2:
		sc.Split(bufio.ScanRunes)
	case 3:
		sc.Split(bufio.ScanBytes)
	}
	if max > 0 {
		sc.Buffer(make([]byte, 0, 16), max)
	}
	n := 0
	for sc.Scan() {
		fmt.Printf("%q ", sc.Text())
		n++
	}
	fmt.Println(n, sc.Err())
}

func main() {
	ins := []string{
` + goList(ins) + `	}
	steps := []int{1, 3, 4096}
	for i := range ins {
		for mode := 0; mode < 4; mode++ {
			for _, step := range steps {
				scan(clone(ins[i]), step, mode, 0)
			}
		}
		scan(clone(ins[i]), 2, 0, 20)
		scan(clone(ins[i]), 2, 1, 20)
	}
	durs := []int64{
` + dlist.String() + `	}
	ms := []int64{0, 1, 7, 1000, 1e6, 1e9, 60e9, 3600e9, -5}
	for _, d := range durs {
		dd := time.Duration(d)
		fmt.Print(dd.String() + " " + dd.Abs().String())
		for _, m := range ms {
			fmt.Print(" " + dd.Round(time.Duration(m)).String() + "/" + dd.Truncate(time.Duration(m)).String())
		}
		fmt.Printf(" %v %v %v\n", dd.Seconds(), dd.Minutes(), dd.Hours())
	}
}
`
	diffRun(t, src, want.String())
}

// goScan is the Go side of TestStdDifferentialIO.
func goScan(data string, mode, max int) string {
	var out strings.Builder
	sc := bufio.NewScanner(iotest.OneByteReader(strings.NewReader(data)))
	switch mode {
	case 1:
		sc.Split(bufio.ScanWords)
	case 2:
		sc.Split(bufio.ScanRunes)
	case 3:
		sc.Split(bufio.ScanBytes)
	}
	if max > 0 {
		sc.Buffer(make([]byte, 0, 16), max)
	}
	n := 0
	for sc.Scan() {
		fmt.Fprintf(&out, "%q ", sc.Text())
		n++
	}
	fmt.Fprintln(&out, n, sc.Err())
	return out.String()
}
