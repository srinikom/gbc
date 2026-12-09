package driver

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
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
	diffRunEnv(t, src, []diffCase{{want: want}})
}

// A diffCase is one run of a differential program: its environment
// additions and the expected output.
type diffCase struct {
	env  []string
	want string
}

// diffRunEnv compiles a GBC program once and runs it for each case.
func diffRunEnv(t *testing.T, src string, cases []diffCase) {
	t.Helper()
	if d := os.Getenv("GBC_DIFF_DUMP"); d != "" {
		os.WriteFile(filepath.Join(d, t.Name()+".go"), []byte(src), 0o644)
	}
	res := CompileSource("diff.go", []byte(src))
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(res.Out, exe, BuildOptions{LeakCheck: true, Opt: "-O1"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		diffExec(t, exe, c)
	}
}

func diffExec(t *testing.T, exe string, c diffCase) {
	t.Helper()
	want := c.want
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(exe)
	if c.env != nil {
		cmd.Env = append(os.Environ(), c.env...)
	}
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
			t.Errorf("line %d (env %q):\n  gbc: %s\n  go:  %s", i+1, c.env, g, w)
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

// TestStdDifferentialCmp: cmp.Less and cmp.Compare (written in Go and
// lowered, M53 T3) on integers, floats with NaNs and signed zeros, and
// the strings corpus.
func TestStdDifferentialCmp(t *testing.T) {
	ins := diffStrings(40, 3)
	ints := []int{-3, -1, 0, 1, 2, 7, -9223372036854775808, 9223372036854775807}
	src := `package main

import (
	"cmp"
	"fmt"
	"math"
)

func main() {
	ints := []int{-3, -1, 0, 1, 2, 7, -9223372036854775808, 9223372036854775807}
	nan := math.NaN()
	fl := []float64{nan, math.Inf(-1), -1.5, math.Copysign(0, -1), 0, 2.25, math.Inf(1)}
	in := []string{
` + goList(ins) + `	}
	for _, x := range ints {
		for _, y := range ints {
			fmt.Println(cmp.Less(x, y), cmp.Compare(x, y))
		}
	}
	for _, x := range fl {
		for _, y := range fl {
			fmt.Println(cmp.Less(x, y), cmp.Compare(x, y))
		}
	}
	for i := range in {
		for j := range in {
			fmt.Println(cmp.Less(clone(in[i]), clone(in[j])), cmp.Compare(clone(in[i]), clone(in[j])))
		}
	}
}
`
	var w strings.Builder
	nan := math.NaN()
	fl := []float64{nan, math.Inf(-1), -1.5, math.Copysign(0, -1), 0, 2.25, math.Inf(1)}
	for _, x := range ints {
		for _, y := range ints {
			fmt.Fprintln(&w, cmp.Less(x, y), cmp.Compare(x, y))
		}
	}
	for _, x := range fl {
		for _, y := range fl {
			fmt.Fprintln(&w, cmp.Less(x, y), cmp.Compare(x, y))
		}
	}
	for _, x := range ins {
		for _, y := range ins {
			fmt.Fprintln(&w, cmp.Less(x, y), cmp.Compare(x, y))
		}
	}
	diffRun(t, src, w.String())
}

// TestStdDifferentialIterators: the library iterators (docs/design/0034-
// iterators.md decision 6) over the strings corpus and random slices and
// maps; every loop breaks early once to exercise the iterators' exits.
func TestStdDifferentialIterators(t *testing.T) {
	ins := append(diffStrings(120, 7), "one\ntwo\n\nthree", "\n", "x\n", "\n\nend")
	seps := []string{"", "a", ",", " ", "é", "\xff", "ab"}
	r := rand.New(rand.NewSource(5))
	var ints [][]int
	var strs [][]string
	for i := 0; i < 30; i++ {
		var a []int
		var b []string
		for k := r.Intn(12); k > 0; k-- {
			a = append(a, r.Intn(20)-10)
			b = append(b, diffStrings(0, 0)[r.Intn(28)])
		}
		ints = append(ints, a)
		strs = append(strs, b)
	}
	intList := func(a []int) string {
		var w strings.Builder
		w.WriteString("{")
		for i, x := range a {
			if i > 0 {
				w.WriteString(", ")
			}
			fmt.Fprint(&w, x)
		}
		w.WriteString("}")
		return w.String()
	}
	var ilist, slist strings.Builder
	for i := range ints {
		fmt.Fprintf(&ilist, "\t\t%s,\n", intList(ints[i]))
		fmt.Fprintf(&slist, "\t\t{\n%s\t\t},\n", goList(strs[i]))
	}
	src := `package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func main() {
	in := []string{
` + goList(ins) + `	}
	seps := []string{
` + goList(seps) + `	}
	for i := range in {
		a := &in[i]
		for f := range strings.FieldsSeq(a) {
			fmt.Printf("%q ", f)
		}
		fmt.Println()
		n := 0
		for l := range strings.Lines(a) {
			fmt.Printf("%q ", l)
			n++
			if n == 2 {
				break
			}
		}
		fmt.Println()
		for j := range seps {
			for p := range strings.SplitSeq(a, &seps[j]) {
				fmt.Printf("%q ", p)
			}
			fmt.Println()
		}
	}
	ints := [][]int{
` + ilist.String() + `	}
	strs := [][]string{
` + slist.String() + `	}
	for i := range ints {
		xs := &ints[i]
		for k, v := range slices.All(xs) {
			fmt.Print(k, ":", v, " ")
		}
		for k, v := range slices.Backward(xs) {
			if k < len(*xs)-3 {
				break
			}
			fmt.Print(k, ":", v, " ")
		}
		fmt.Println(slices.Collect(slices.Values(xs)), slices.Sorted(slices.Values(xs)))
		ws := &strs[i]
		for k, w := range slices.All(ws) {
			fmt.Printf("%d:%q ", k, *w)
		}
		for k, w := range slices.Backward(ws) {
			fmt.Printf("%d:%q ", k, *w)
		}
		fmt.Printf("%q %q\n", slices.Collect(slices.Values(ws)), slices.Sorted(slices.Values(ws)))
		m := map[string]int{}
		for k, w := range slices.All(ws) {
			m[clone(*w)] = k
		}
		sum := 0
		for _, v := range maps.All(&m) {
			sum += v
		}
		vsum := 0
		for v := range maps.Values(&m) {
			vsum += v
		}
		c := maps.Collect(maps.All(&m))
		fmt.Printf("%q %v %d %d %d\n", slices.Sorted(maps.Keys(&m)), slices.Sorted(maps.Values(&m)), sum, vsum, len(c))
		d := maps.Collect(maps.All(&m))
		if len(*ws) > 0 && len((*ws)[0])%2 == 1 {
			d[clone((*ws)[0])] = d[clone((*ws)[0])] + 1
		}
		e := map[string]int{}
		fmt.Println(maps.Equal(&m, &c), maps.Equal(&m, &d), maps.Equal(&m, &e), maps.Equal(&e, &e))
	}
}
`
	var w strings.Builder
	for _, a := range ins {
		for f := range strings.FieldsSeq(a) {
			fmt.Fprintf(&w, "%q ", f)
		}
		fmt.Fprintln(&w)
		n := 0
		for l := range strings.Lines(a) {
			fmt.Fprintf(&w, "%q ", l)
			n++
			if n == 2 {
				break
			}
		}
		fmt.Fprintln(&w)
		for _, sep := range seps {
			for p := range strings.SplitSeq(a, sep) {
				fmt.Fprintf(&w, "%q ", p)
			}
			fmt.Fprintln(&w)
		}
	}
	for i := range ints {
		xs := ints[i]
		for k, v := range slices.All(xs) {
			fmt.Fprint(&w, k, ":", v, " ")
		}
		for k, v := range slices.Backward(xs) {
			if k < len(xs)-3 {
				break
			}
			fmt.Fprint(&w, k, ":", v, " ")
		}
		fmt.Fprintln(&w, slices.Collect(slices.Values(xs)), slices.Sorted(slices.Values(xs)))
		ws := strs[i]
		for k, s := range slices.All(ws) {
			fmt.Fprintf(&w, "%d:%q ", k, s)
		}
		for k, s := range slices.Backward(ws) {
			fmt.Fprintf(&w, "%d:%q ", k, s)
		}
		fmt.Fprintf(&w, "%q %q\n", slices.Collect(slices.Values(ws)), slices.Sorted(slices.Values(ws)))
		m := map[string]int{}
		for k, s := range slices.All(ws) {
			m[s] = k
		}
		sum, vsum := 0, 0
		for _, v := range maps.All(m) {
			sum += v
		}
		for v := range maps.Values(m) {
			vsum += v
		}
		c := maps.Collect(maps.All(m))
		fmt.Fprintf(&w, "%q %v %d %d %d\n", slices.Sorted(maps.Keys(m)), slices.Sorted(maps.Values(m)), sum, vsum, len(c))
		d := maps.Clone(m)
		if len(ws) > 0 && len(ws[0])%2 == 1 {
			d[ws[0]] = d[ws[0]] + 1
		}
		e := map[string]int{}
		fmt.Fprintln(&w, maps.Equal(m, c), maps.Equal(m, d), maps.Equal(m, e), maps.Equal(e, e))
	}
	diffRun(t, src, w.String())
}

// TestStdDifferentialZones: time zones (docs/design/0035 decision 2) —
// LoadLocation over zones of both hemispheres and odd rules, instants at
// and around every zone transition plus seeded random ones, Date across
// DST gaps and overlaps, error texts, Local under several TZ settings,
// and truncated TZif data.
func TestStdDifferentialZones(t *testing.T) {
	cands := []string{"America/New_York", "America/Los_Angeles", "America/Sao_Paulo", "America/Santiago",
		"America/St_Johns", "America/Caracas", "America/Havana", "America/Godthab", "Europe/London", "Europe/Dublin",
		"Europe/Berlin", "Europe/Moscow", "Europe/Lisbon", "Africa/Casablanca", "Africa/Cairo", "Asia/Tehran",
		"Asia/Kolkata", "Asia/Kathmandu", "Asia/Tokyo", "Asia/Shanghai", "Australia/Sydney", "Australia/Lord_Howe",
		"Australia/Adelaide", "Pacific/Chatham", "Pacific/Apia", "Pacific/Kiritimati", "Antarctica/Troll",
		"Etc/GMT-14", "Etc/GMT+12", "EST5EDT", "CET", "Factory", "UTC", "",
		"Nowhere/City", "../etc/passwd", "/etc/localtime", "America", "America/New_York/x"}
	var zones []string
	for _, z := range cands {
		if z != "" && z != "Local" && !strings.Contains(z, "..") && !strings.HasPrefix(z, "/") && z != "Nowhere/City" && z != "America/New_York/x" {
			if _, err := os.Stat("/usr/share/zoneinfo/" + z); err != nil {
				continue // not installed: Go would use its embedded copy
			}
		}
		zones = append(zones, z)
	}
	r := rand.New(rand.NewSource(11))
	var secs []int64
	for i := 0; i < 40; i++ {
		secs = append(secs, r.Int63n(8e9)-3e9)
	}
	secs = append(secs, -1e11, 1e11, 0, -1)
	// transition edges, from Go
	edges := map[string][]int64{}
	for _, z := range zones {
		loc, err := time.LoadLocation(z)
		if err != nil || z == "Local" {
			continue
		}
		var es []int64
		at := time.Unix(-3e9, 0).In(loc)
		for k := 0; k < 300 && at.Unix() < 5e9; k++ {
			_, end := at.ZoneBounds()
			if end.IsZero() {
				break
			}
			if k%7 == 0 || end.Year() > 2030 && end.Year() < 2040 {
				es = append(es, end.Unix()-1, end.Unix())
			}
			at = end
		}
		edges[z] = es
	}
	var zl, el strings.Builder
	for _, z := range zones {
		fmt.Fprintf(&zl, "\t\t%q,\n", z)
		el.WriteString("\t\t{")
		for i, e := range edges[z] {
			if i > 0 {
				el.WriteString(", ")
			}
			fmt.Fprint(&el, e)
		}
		el.WriteString("},\n")
	}
	var sl strings.Builder
	for i, x := range secs {
		if i > 0 {
			sl.WriteString(", ")
		}
		fmt.Fprint(&sl, x)
	}
	src := `package main

import (
	"fmt"
	"os"
	"time"
)

func show(t time.Time) {
	n, off := t.Zone()
	y, m, d := t.Date()
	h, mi, s := t.Clock()
	yy, wk := t.ISOWeek()
	st, en := t.ZoneBounds()
	fmt.Println(t.Unix(), n, off, t.IsDST(), y, m, d, h, mi, s, t.Weekday(), t.YearDay(), yy, wk, st.IsZero(), st.Unix(), en.IsZero(), en.Unix())
}

func main() {
	zones := []string{
` + zl.String() + `	}
	edges := [][]int64{
` + el.String() + `	}
	secs := []int64{` + sl.String() + `}
	for i := range zones {
		loc, err := time.LoadLocation(&zones[i])
		if err != nil {
			fmt.Println(zones[i], "err:", err)
			continue
		}
		fmt.Println(zones[i], loc)
		for _, x := range secs {
			show(time.Unix(x, 0).In(loc))
		}
		for _, x := range edges[i] {
			t := time.Unix(x, 0).In(loc)
			show(t)
			y, m, d := t.Date()
			h, mi, _ := t.Clock()
			// the same wall clock, and the hour after it, through Date
			fmt.Println(time.Date(y, m, d, h, mi, 30, 7, loc).Unix(), time.Date(y, m, d, h+1, mi-61, 0, 0, loc).Unix(), time.Date(y, m+13, d-40, h, mi, 0, 0, loc).Unix())
		}
	}
	f := time.FixedZone(&"F", -12345)
	fmt.Println(f, time.Unix(1e9, 0).In(f).Hour(), time.FixedZone(&"F", -12345), time.FixedZone(&"", 7200))
	data, err := os.ReadFile(&"/usr/share/zoneinfo/Europe/Berlin")
	if err != nil {
		fmt.Println(err)
		return
	}
	for n := 0; n <= len(data); n += 1 + n/3 {
		l, err := time.LoadLocationFromTZData(&"Berlin", data[:n])
		if err != nil {
			fmt.Println(n, err)
		} else {
			fmt.Println(n, l, time.Unix(1e9, 0).In(l).Hour())
		}
	}
	zn, zoff := time.Unix(1e9, 0).Zone()
	fmt.Println(time.Local, time.Unix(1e9, 0).Local().Hour(), zn, zoff)
}
`
	var w strings.Builder
	show := func(t time.Time) {
		n, off := t.Zone()
		y, m, d := t.Date()
		h, mi, s := t.Clock()
		yy, wk := t.ISOWeek()
		st, en := t.ZoneBounds()
		fmt.Fprintln(&w, t.Unix(), n, off, t.IsDST(), y, m, d, h, mi, s, t.Weekday(), t.YearDay(), yy, wk, st.IsZero(), st.Unix(), en.IsZero(), en.Unix())
	}
	for _, z := range zones {
		loc, err := time.LoadLocation(z)
		if err != nil {
			fmt.Fprintln(&w, z, "err:", err)
			continue
		}
		fmt.Fprintln(&w, z, loc)
		for _, x := range secs {
			show(time.Unix(x, 0).In(loc))
		}
		for _, x := range edges[z] {
			t := time.Unix(x, 0).In(loc)
			show(t)
			y, m, d := t.Date()
			h, mi, _ := t.Clock()
			fmt.Fprintln(&w, time.Date(y, m, d, h, mi, 30, 7, loc).Unix(), time.Date(y, m, d, h+1, mi-61, 0, 0, loc).Unix(), time.Date(y, m+13, d-40, h, mi, 0, 0, loc).Unix())
		}
	}
	f := time.FixedZone("F", -12345)
	fmt.Fprintln(&w, f, time.Unix(1e9, 0).In(f).Hour(), time.FixedZone("F", -12345), time.FixedZone("", 7200))
	data, err := os.ReadFile("/usr/share/zoneinfo/Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	for n := 0; n <= len(data); n += 1 + n/3 {
		l, err := time.LoadLocationFromTZData("Berlin", data[:n])
		if err != nil {
			fmt.Fprintln(&w, n, err)
		} else {
			fmt.Fprintln(&w, n, l, time.Unix(1e9, 0).In(l).Hour())
		}
	}
	common := w.String()
	// Local under TZ settings, with Go's equivalent location
	var cases []diffCase
	for _, c := range []struct{ tz, name string }{
		{"Australia/Sydney", "Australia/Sydney"}, {":America/New_York", "America/New_York"}, {"", "UTC"},
		{"UTC", "UTC"}, {"/usr/share/zoneinfo/Asia/Tokyo", "/usr/share/zoneinfo/Asia/Tokyo"}, {"Bogus/Zone", "UTC"},
	} {
		var loc *time.Location
		switch {
		case c.name == "UTC":
			loc = time.FixedZone("UTC", 0)
		case strings.HasPrefix(c.name, "/"):
			b, err := os.ReadFile(c.name)
			if err != nil {
				t.Skip(err)
			}
			loc, _ = time.LoadLocationFromTZData(c.name, b)
		default:
			loc, _ = time.LoadLocation(c.name)
		}
		u := time.Unix(1e9, 0).In(loc)
		n, off := u.Zone()
		if c.name == "UTC" {
			n = "UTC"
		}
		cases = append(cases, diffCase{env: []string{"TZ=" + c.tz}, want: common + fmt.Sprintln(c.name, u.Hour(), n, off)})
	}
	if _, set := os.LookupEnv("TZ"); !set {
		// no TZ: /etc/localtime, named Local (Go's own Local here)
		n, off := time.Unix(1e9, 0).Zone()
		cases = append(cases, diffCase{want: common + fmt.Sprintln(time.Local, time.Unix(1e9, 0).Hour(), n, off)})
	}
	diffRunEnv(t, src, cases)
}

// TestStdDifferentialCalendar compares calendar time (M39 T2, 0035
// decision 1) with Go: Time.String, fields, Add/AddDate/Sub/Truncate/
// Round, In, Unix*, comparisons and Date normalization over generated
// instants in several zones.
func TestStdDifferentialCalendar(t *testing.T) {
	var zones []string
	for _, z := range []string{"America/New_York", "Europe/London", "Asia/Kolkata", "Australia/Lord_Howe", "Pacific/Chatham", "America/Santiago"} {
		if _, err := os.Stat("/usr/share/zoneinfo/" + z); err == nil {
			zones = append(zones, z)
		}
	}
	r := rand.New(rand.NewSource(17))
	type inst struct{ sec, nsec int64 }
	var ins []inst
	for i := 0; i < 60; i++ {
		ins = append(ins, inst{r.Int63n(1e10) - 4e9, r.Int63n(2e9) - 5e8})
	}
	ins = append(ins, inst{0, 0}, inst{-62135596800, 0}, inst{-62135596801, 999999999}, inst{253402300799, 999999999},
		inst{1e12, 1}, inst{-1e12, -1}, inst{951782400, 0}, inst{4107542400, 0}, inst{-2208988800, 500000000})
	durs := []time.Duration{0, 1, -1, time.Second, 7*time.Minute + 13, time.Hour, -time.Hour, 24 * time.Hour,
		1500 * time.Millisecond, 1<<63 - 1, -1 << 63, 1000 * 24 * time.Hour, 3 * time.Nanosecond, 90 * time.Minute}
	type ymd struct{ y, m, d int }
	var adds []ymd
	for i := 0; i < 6; i++ {
		adds = append(adds, ymd{r.Intn(41) - 20, r.Intn(41) - 20, r.Intn(801) - 400})
	}
	adds = append(adds, ymd{0, 1, 0}, ymd{1, 0, 0}, ymd{0, 0, 1}, ymd{-1, -1, -1}, ymd{0, 13, -31})
	var il, dl, al, zl strings.Builder
	for _, x := range ins {
		fmt.Fprintf(&il, "{%d, %d}, ", x.sec, x.nsec)
	}
	for _, d := range durs {
		fmt.Fprintf(&dl, "%d, ", int64(d))
	}
	for _, a := range adds {
		fmt.Fprintf(&al, "{%d, %d, %d}, ", a.y, a.m, a.d)
	}
	for _, z := range zones {
		fmt.Fprintf(&zl, "%q, ", z)
	}
	src := `package main

import (
	"fmt"
	"time"
)

type inst struct{ sec, nsec int64 }

type ymd struct{ y, m, d int }

func show(t time.Time) {
	fmt.Println(t, t.Unix(), t.UnixMilli(), t.UnixMicro(), t.UnixNano(), t.Nanosecond(), t.Month(), t.Weekday(), t.YearDay(), t.IsZero())
}

func main() {
	ins := []inst{` + il.String() + `}
	durs := []time.Duration{` + dl.String() + `}
	adds := []ymd{` + al.String() + `}
	names := []string{` + zl.String() + `}
	locs := []time.Location{time.UTC, time.FixedZone(&"X", -34567)}
	for i := range names {
		l, _ := time.LoadLocation(&names[i])
		locs = append(locs, l)
	}
	prev := time.Unix(0, 0)
	for _, x := range ins {
		for _, loc := range locs {
			t := time.Unix(x.sec, x.nsec).In(loc)
			show(t)
			fmt.Println(t.Sub(prev), prev.Sub(t), t.Equal(prev), t.Before(prev), t.After(prev), t.Compare(prev), t.UTC().Equal(t))
			for _, d := range durs {
				fmt.Println(d, t.Add(d), t.Truncate(d), t.Round(d))
			}
			for _, a := range adds {
				u := t.AddDate(a.y, a.m, a.d)
				fmt.Println(u, u.Sub(t))
			}
			y, m, d := t.Date()
			h, mi, s := t.Clock()
			fmt.Println(time.Date(y, m, d, h, mi, s, t.Nanosecond(), loc).Equal(t), time.Date(y+1, m-14, d+45, h-30, mi+100, s-70, t.Nanosecond()+2e9, loc))
			prev = t
		}
	}
	fmt.Println(time.Time{}, time.Time{}.Unix(), time.Time{}.IsZero(), time.UnixMilli(-1), time.UnixMicro(1e15).UTC())
}
`
	var w strings.Builder
	show := func(t time.Time) {
		fmt.Fprintln(&w, t, t.Unix(), t.UnixMilli(), t.UnixMicro(), t.UnixNano(), t.Nanosecond(), t.Month(), t.Weekday(), t.YearDay(), t.IsZero())
	}
	locs := []*time.Location{time.UTC, time.FixedZone("X", -34567)}
	for _, z := range zones {
		l, _ := time.LoadLocation(z)
		locs = append(locs, l)
	}
	prev := time.Unix(0, 0)
	for _, x := range ins {
		for _, loc := range locs {
			t := time.Unix(x.sec, x.nsec).In(loc)
			show(t)
			fmt.Fprintln(&w, t.Sub(prev), prev.Sub(t), t.Equal(prev), t.Before(prev), t.After(prev), t.Compare(prev), t.UTC().Equal(t))
			for _, d := range durs {
				fmt.Fprintln(&w, d, t.Add(d), t.Truncate(d), t.Round(d))
			}
			for _, a := range adds {
				u := t.AddDate(a.y, a.m, a.d)
				fmt.Fprintln(&w, u, u.Sub(t))
			}
			y, m, d := t.Date()
			h, mi, s := t.Clock()
			fmt.Fprintln(&w, time.Date(y, m, d, h, mi, s, t.Nanosecond(), loc).Equal(t), time.Date(y+1, m-14, d+45, h-30, mi+100, s-70, t.Nanosecond()+2e9, loc))
			prev = t
		}
	}
	fmt.Fprintln(&w, time.Time{}, time.Time{}.Unix(), time.Time{}.IsZero(), time.UnixMilli(-1).UTC(), time.UnixMicro(1e15).UTC())
	diffRunEnv(t, src, []diffCase{{env: []string{"TZ=UTC"}, want: w.String()}})
}

// timeLayouts are the layouts of the Format/Parse differential tests: all
// of Go's predefined layouts and custom ones covering every element.
var timeLayouts = []string{time.Layout, time.ANSIC, time.UnixDate, time.RubyDate, time.RFC822, time.RFC822Z,
	time.RFC850, time.RFC1123, time.RFC1123Z, time.RFC3339, time.RFC3339Nano, time.Kitchen, time.Stamp,
	time.StampMilli, time.StampMicro, time.StampNano, time.DateTime, time.DateOnly, time.TimeOnly,
	"Monday, January 2, 2006 at 3:04pm (MST)", "Mon Jan _2 2006 __2 002 15h04m05s", "2006-01-02T15:04:05.000000Z07:00:00",
	"06/1/2 3:4:5 PM -07", "20060102150405.999999999 Z0700", "Jan 2006 2 15:04:05,000 -07:00:00", "2006 Jan _2 Z070000",
	"2006-01-02 15:04:05.9 -070000 MST", "Janx Mondayy 2006", "_2006 _2 __2", ".00 ,99 .9 2006", "15:04 03 3 pm PM", "",
	"literal text only", "2006-01-02 15:04:05.000000000 -0700 MST"}

func timeResult(w io.Writer, t time.Time, err error) {
	if err != nil {
		fmt.Fprintln(w, "err:", err)
		return
	}
	fmt.Fprintln(w, t, t.Unix(), t.Nanosecond())
}

// TestStdDifferentialFormat compares Format, Parse, ParseInLocation and
// their errors with Go (M39 T3, 0035 decision 3): every layout x
// instants in several zones, the formatted strings parsed back, and
// mutations of them (bytes dropped, changed, inserted) for the errors.
// The program runs with TZ=UTC; Go's side uses ParseInLocation(UTC) for
// Parse, which then behaves the same.
func TestStdDifferentialFormat(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	kol, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Skip(err)
	}
	locs := []*time.Location{time.UTC, time.FixedZone("", -34567), ny, kol}
	r := rand.New(rand.NewSource(23))
	type inst struct {
		sec, nsec int64
		loc       int
	}
	var ins []inst
	for i := 0; i < 24; i++ {
		ins = append(ins, inst{r.Int63n(5e9) - 2e9, r.Int63n(1e9), i % len(locs)})
	}
	ins = append(ins, inst{0, 0, 0}, inst{-62135596800, 0, 0}, inst{253402300799, 999999999, 2}, inst{1710054000, 1000, 2},
		inst{-62198755200, 5, 1}, inst{1e5, 120000000, 3})
	var bad []string
	mutate := func(s string) string {
		if s == "" {
			return "x"
		}
		b := []byte(s)
		k := r.Intn(len(b))
		switch r.Intn(4) {
		case 0:
			b = append(b[:k], b[k+1:]...)
		case 1:
			b[k] = "0123456789 :.,-+ZAPMSTJanFebMon"[r.Intn(31)]
		case 2:
			b = append(b[:k], append([]byte{"9 :.Z+"[r.Intn(6)]}, b[k:]...)...)
		default:
			b = append(b, " x"[r.Intn(2)])
		}
		return string(b)
	}
	var w strings.Builder
	for li, l := range timeLayouts {
		for _, x := range ins {
			tm := time.Unix(x.sec, x.nsec).In(locs[x.loc])
			s := tm.Format(l)
			fmt.Fprintf(&w, "%q\n", s)
			pt, err := time.ParseInLocation(l, s, time.UTC)
			timeResult(&w, pt, err)
			pt, err = time.ParseInLocation(l, s, ny)
			timeResult(&w, pt, err)
			if (li+int(x.sec))%3 == 0 {
				m := mutate(s)
				bad = append(bad, m)
				pt, err = time.ParseInLocation(l, m, time.UTC)
				timeResult(&w, pt, err)
			}
		}
	}
	for _, d := range []string{"1h2m3.5s", "-1.5h", "+300ms", ".5us", "1µs", "2μs", "0", "-0", "", "+", "1", "1x", ".s", "1.s",
		"9223372036854775807ns", "9223372036854775808ns", "-9223372036854775808ns", "2562047h47m16.854775807s",
		"2562047h47m16.854775808s", "1.0000000000000000000001h", "3h-1m", "1h 2m", "0.000000001s", "1e3s"} {
		v, err := time.ParseDuration(d)
		fmt.Fprintln(&w, v, err)
	}
	var ll, il, bl strings.Builder
	for _, l := range timeLayouts {
		fmt.Fprintf(&ll, "%q, ", l)
	}
	for _, x := range ins {
		fmt.Fprintf(&il, "{%d, %d, %d}, ", x.sec, x.nsec, x.loc)
	}
	for _, b := range bad {
		fmt.Fprintf(&bl, "%q, ", b)
	}
	src := `package main

import (
	"fmt"
	"time"
)

type inst struct {
	sec, nsec int64
	loc       int
}

func result(t time.Time, err error) {
	if err != nil {
		fmt.Println("err:", err)
		return
	}
	fmt.Println(t, t.Unix(), t.Nanosecond())
}

func main() {
	ny, _ := time.LoadLocation(&"America/New_York")
	kol, _ := time.LoadLocation(&"Asia/Kolkata")
	locs := []time.Location{time.UTC, time.FixedZone(&"", -34567), ny, kol}
	layouts := []string{` + ll.String() + `}
	ins := []inst{` + il.String() + `}
	bad := []string{` + bl.String() + `}
	nb := 0
	for li := range layouts {
		l := &layouts[li]
		for _, x := range ins {
			s := time.Unix(x.sec, x.nsec).In(locs[x.loc]).Format(l)
			fmt.Printf("%q\n", s)
			result(time.Parse(l, &s))
			result(time.ParseInLocation(l, &s, ny))
			if (li+int(x.sec))%3 == 0 {
				result(time.Parse(l, &bad[nb]))
				nb++
			}
		}
	}
	durs := []string{"1h2m3.5s", "-1.5h", "+300ms", ".5us", "1µs", "2μs", "0", "-0", "", "+", "1", "1x", ".s", "1.s",
		"9223372036854775807ns", "9223372036854775808ns", "-9223372036854775808ns", "2562047h47m16.854775807s",
		"2562047h47m16.854775808s", "1.0000000000000000000001h", "3h-1m", "1h 2m", "0.000000001s", "1e3s"}
	for i := range durs {
		v, err := time.ParseDuration(&durs[i])
		fmt.Println(v, err)
	}
}
`
	diffRunEnv(t, src, []diffCase{{env: []string{"TZ=UTC"}, want: w.String()}})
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

// byLen sorts strings by length (the Go side of the sort.Interface
// differential case in TestStdDifferentialSort).
type byLen []string

func (s byLen) Len() int           { return len(s) }
func (s byLen) Less(i, j int) bool { return len(s[i]) < len(s[j]) }
func (s byLen) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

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
	// sort.Interface over strings by length: many visible ties
	src.WriteString(`type byLen []string

func (s ref[byLen]) Len() int           { return len(*s) }
func (s ref[byLen]) Less(i, j int) bool { return len((*s)[i]) < len((*s)[j]) }
func (s mut[byLen]) Swap(i, j int)      { (*s)[i], (*s)[j] = (*s)[j], (*s)[i] }

`)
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
		u, v := clone(s), clone(s)
		c, d := clone(a), clone(a)
		bl, bs := byLen(clone(s)), byLen(clone(s))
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
		byLen := func(x, y ref[string]) int { return len(*x) - len(*y) }
		slices.SortFunc(mut(u), byLen)
		slices.SortStableFunc(mut(v), byLen)
		fmt.Printf("%q\n%q\n", u, v)
		fmt.Println(slices.IsSortedFunc(&u, byLen), slices.IsSortedFunc(&s, byLen), slices.IsSortedFunc(&a, func(x, y ref[int]) int { return *y - *x }))
		fmt.Println(slices.IndexFunc(&v, func(x ref[string]) bool { return len(*x) > 1 }), slices.ContainsFunc(&a, func(x ref[int]) bool { return *x > 20 }), slices.IndexFunc(&f, func(x ref[float64]) bool { return *x != *x }))
		mod3 := func(x, y ref[int]) bool { return *x%3 < *y%3 }
		fmt.Println(sort.SliceIsSorted(&c, mod3))
		sort.Slice(mut(c), mod3)
		sort.SliceStable(mut(d), mod3)
		fmt.Println(c)
		fmt.Println(d, sort.SliceIsSorted(&c, mod3), sort.SliceIsSorted(&d, mod3))
		fmt.Println(sort.IsSorted(&bl))
		sort.Sort(mut(bl))
		sort.Stable(mut(bs))
		fmt.Printf("%q\n%q\n", bl, bs)
		fmt.Println(sort.IsSorted(&bl), sort.IsSorted(&bs), sort.Search(len(c), func(i int) bool { return c[i]%3 >= 1 }))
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
		u, v := slices.Clone(s), slices.Clone(s)
		c, d := slices.Clone(a), slices.Clone(a)
		bl, bs := byLen(slices.Clone(s)), byLen(slices.Clone(s))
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
		byLen := func(x, y string) int { return len(x) - len(y) }
		slices.SortFunc(u, byLen)
		slices.SortStableFunc(v, byLen)
		fmt.Fprintf(&w, "%q\n%q\n", u, v)
		fmt.Fprintln(&w, slices.IsSortedFunc(u, byLen), slices.IsSortedFunc(s, byLen), slices.IsSortedFunc(a, func(x, y int) int { return y - x }))
		fmt.Fprintln(&w, slices.IndexFunc(v, func(x string) bool { return len(x) > 1 }), slices.ContainsFunc(a, func(x int) bool { return x > 20 }), slices.IndexFunc(f, func(x float64) bool { return x != x }))
		fmt.Fprintln(&w, sort.SliceIsSorted(c, func(i, j int) bool { return c[i]%3 < c[j]%3 }))
		sort.Slice(c, func(i, j int) bool { return c[i]%3 < c[j]%3 })
		sort.SliceStable(d, func(i, j int) bool { return d[i]%3 < d[j]%3 })
		fmt.Fprintln(&w, c)
		fmt.Fprintln(&w, d, sort.SliceIsSorted(c, func(i, j int) bool { return c[i]%3 < c[j]%3 }), sort.SliceIsSorted(d, func(i, j int) bool { return d[i]%3 < d[j]%3 }))
		fmt.Fprintln(&w, sort.IsSorted(bl))
		sort.Sort(bl)
		sort.Stable(bs)
		fmt.Fprintf(&w, "%q\n%q\n", bl, bs)
		fmt.Fprintln(&w, sort.IsSorted(bl), sort.IsSorted(bs), sort.Search(len(c), func(i int) bool { return c[i]%3 >= 1 }))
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

// chunky's position is a cell: any value may be lent as ref[io.Reader]
// (docs/design/0051-borrowed-interface-send.md).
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

// TestStdDifferentialFmt compares fmt's flags, widths and precisions,
// including * operands and %#v (docs/design/0024-go-compat-gaps.md
// decisions 3 and 4),
// for integers, floats and strings, with run-time formats (every
// combination) and constant formats (a seeded sample).
func TestStdDifferentialFmt(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	ints := []int64{0, 1, -1, 7, 42, -42, 255, 1 << 40, math.MaxInt64, math.MinInt64, 'x', 'é', 0x1F600, 0x110000, 0xD800}
	uints := []uint64{0, 1, 200, math.MaxUint64, 1 << 63}
	var fbits []uint64
	for _, f := range []float64{0, 1, 1.5, 0.1, 2.25, 1e6, 1e21, 1e20, 1e-5, 123456789, 3.14159, 100, 0.000123, 5e-324, math.Inf(1), math.NaN()} {
		fbits = append(fbits, math.Float64bits(f), math.Float64bits(-f))
	}
	strs := []string{"", "a", "abc", "héllo", "tab\t`q`", "日本語", "\xff", "a\"b", "\x01"}
	flags := []string{"", "-", "+", " ", "0", "#", "+0", " 0", "-#", "# ", "#0", "+ ", "-0", "0-"}
	widths := []string{"", "1", "7"}
	precs := []string{"", ".", ".0", ".2", ".5"}
	var intF, floatF, strF []string
	for _, fl := range flags {
		for _, w := range widths {
			for _, p := range precs {
				pre := "%" + fl + w + p // with # and v: %#v, Go syntax (0024 decision 4)
				for _, v := range "dxXobcqUv" {
					intF = append(intF, pre+string(v))
				}
				for _, v := range "fegvEG" {
					floatF = append(floatF, pre+string(v))
				}
				for _, v := range "sqxXv" {
					strF = append(strF, pre+string(v))
				}
			}
		}
	}
	starF := []string{"%*d", "%-*d", "%.*d", "%0*d", "%*.*f", "%*s", "%.*s", "%-*.*q", "%*x", "% *d"}
	starW := []int{-9, -1, 0, 3, 12, 1000001}
	sample := func(fs []string, n int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, fs[r.Intn(len(fs))])
		}
		return out
	}
	ilist := func(xs []int64) string {
		var b strings.Builder
		for _, x := range xs {
			fmt.Fprintf(&b, "\t\t%d,\n", x)
		}
		return b.String()
	}
	ulist := func(xs []uint64) string {
		var b strings.Builder
		for _, x := range xs {
			fmt.Fprintf(&b, "\t\t%d,\n", x)
		}
		return b.String()
	}
	var konst strings.Builder
	var want strings.Builder
	line := func(f string, s string) { want.WriteString(strconv.Quote(f) + " " + s + "\n") }

	// expected output, in the order the program prints
	for _, f := range intF {
		for _, v := range ints {
			line(f, fmt.Sprintf(f, v))
		}
	}
	for _, f := range intF {
		for _, v := range uints {
			line(f, fmt.Sprintf(f, v))
		}
	}
	for _, f := range floatF {
		for _, b := range fbits {
			line(f, fmt.Sprintf(f, math.Float64frombits(b)))
		}
	}
	for _, f := range strF {
		for _, v := range strs {
			line(f, fmt.Sprintf(f, v))
		}
	}
	// run-time formats with * operands: each verb gets an operand of its
	// kind (mismatched verbs are not compared here)
	var stars strings.Builder
	for _, f := range starF {
		val, gval := "42", any(42)
		switch f[len(f)-1] {
		case 'f':
			val, gval = "2.5", 2.5
		case 's', 'q':
			val, gval = `"héllo"`, "héllo"
		}
		fmt.Fprintf(&stars, "\tf = %s\n", strconv.Quote(f))
		for _, w := range starW {
			for _, p := range []int{-2, 0, 3} {
				var args []string
				var gargs []any
				switch strings.Count(f, "*") {
				case 1:
					args, gargs = []string{fmt.Sprint(w), val}, []any{w, gval}
					if strings.Contains(f, ".*") {
						args[0], gargs[0] = fmt.Sprint(p), p
					}
				default:
					args, gargs = []string{fmt.Sprint(w), fmt.Sprint(p), val}, []any{w, p, gval}
				}
				fmt.Fprintf(&stars, "\tfmt.Println(%s, fmt.Sprintf(f, %s))\n", strconv.Quote(strconv.Quote(f)), strings.Join(args, ", "))
				line(f, fmt.Sprintf(f, gargs...))
			}
		}
		// operands that are not ints: %!(BADWIDTH), %!(BADPREC)
		bad, gbad := []string{`"w"`, val}, []any{"w", gval}
		if strings.Count(f, "*") == 2 {
			bad, gbad = []string{"uint8(3)", "1.5", val}, []any{uint8(3), 1.5, gval}
		}
		fmt.Fprintf(&stars, "\tfmt.Println(%s, fmt.Sprintf(f, %s))\n", strconv.Quote(strconv.Quote(f)), strings.Join(bad, ", "))
		line(f, fmt.Sprintf(f, gbad...))
	}
	wantRT := want.String() // the run-time format sections
	for _, kind := range []string{"int", "float", "str"} {
		var fs []string
		var loop string
		switch kind {
		case "int":
			fs, loop = sample(intF, 120), "for _, v := range ints {"
		case "float":
			fs, loop = sample(floatF, 80), "for _, b := range fbits {\n\t\tv := math.Float64frombits(b)"
		case "str":
			fs, loop = sample(strF, 60), "for i := range strs {\n\t\tv := &strs[i]"
		}
		for _, f := range fs {
			fmt.Fprintf(&konst, "\t%s\n\t\tfmt.Println(%s, fmt.Sprintf(%s, v))\n\t}\n", loop, strconv.Quote(strconv.Quote(f)), strconv.Quote(f))
			switch kind {
			case "int":
				for _, v := range ints {
					line(f, fmt.Sprintf(f, v))
				}
			case "float":
				for _, b := range fbits {
					line(f, fmt.Sprintf(f, math.Float64frombits(b)))
				}
			case "str":
				for _, v := range strs {
					line(f, fmt.Sprintf(f, v))
				}
			}
		}
	}
	// constant formats with * operands
	for _, w := range starW {
		fmt.Fprintf(&konst, "\tfmt.Println(%s, fmt.Sprintf(\"%%*d|%%-*.*f|%%.*s\", %d, 42, %d, 2, 3.14159, 2, \"héllo\"))\n", strconv.Quote(strconv.Quote("%*d|%-*.*f|%.*s")), w, w)
		line("%*d|%-*.*f|%.*s", fmt.Sprintf("%*d|%-*.*f|%.*s", w, 42, w, 2, 3.14159, 2, "héllo"))
	}

	head := `package main

import (
	"fmt"
	"math"
	"strconv"
)

func main() {
	ints := []int64{
` + ilist(ints) + `	}
	uints := []uint64{
` + ulist(uints) + `	}
	fbits := []uint64{
` + ulist(fbits) + `	}
	strs := []string{
` + goList(strs) + `	}
	intF := []string{
` + goList(intF) + `	}
	floatF := []string{
` + goList(floatF) + `	}
	strF := []string{
` + goList(strF) + `	}
	for i := range intF {
		f := &intF[i]
		for _, v := range ints {
			fmt.Println(strconv.Quote(f), fmt.Sprintf(*f, v))
		}
	}
	for i := range intF {
		f := &intF[i]
		for _, v := range uints {
			fmt.Println(strconv.Quote(f), fmt.Sprintf(*f, v))
		}
	}
	for i := range floatF {
		f := &floatF[i]
		for _, b := range fbits {
			fmt.Println(strconv.Quote(f), fmt.Sprintf(*f, math.Float64frombits(b)))
		}
	}
	for i := range strF {
		f := &strF[i]
		for j := range strs {
			fmt.Println(strconv.Quote(f), fmt.Sprintf(*f, &strs[j]))
		}
	}
	f := ""
` + stars.String()
	src := head + konst.String() + "}\n"
	diffRun(t, src, want.String())
	// the run-time format sections again, calling through fmt function
	// values (0032 decision 6: the dynamic printer must match the direct
	// calls; every format of these sections reaches it at run time). The
	// constant-format sample is left out: through a value its formats are
	// run-time formats too, and its 260 loops make borrow checking slow
	// (super-quadratic in loops with borrows per function; see
	// progress/M37-gobyexample-translator.md).
	t.Run("values", func(t *testing.T) {
		diffRun(t, fmtValueCalls(t, head+"}\n"), wantRT)
	})
}

// fmtValueCalls rewrites the direct fmt.Println and fmt.Sprintf calls of
// the TestStdDifferentialFmt program into calls of fmt function values
// (pl := fmt.Println; sf := fmt.Sprintf), whose arguments are borrowed.
func fmtValueCalls(t *testing.T, src string) string {
	r := strings.NewReplacer(
		"fmt.Println(", "pl(",
		"fmt.Sprintf(*f, ", "sf(f, ",
		"fmt.Sprintf(f, ", "sf(&f, ",
		"fmt.Sprintf(\"", "sf(&\"",
	)
	out := r.Replace(src)
	out = strings.Replace(out, "func main() {\n", "func main() {\n\tpl := fmt.Println\n\tsf := fmt.Sprintf\n", 1)
	if strings.Contains(out, "fmt.Println(") || strings.Contains(out, "fmt.Sprintf(") {
		t.Fatal("fmtValueCalls: a direct call is left")
	}
	return out
}

// TestStdDifferentialErrors: strconv and os errors wrapped with %w and by
// a user type, inspected with errors.Is and errors.Unwrap
// (docs/design/0028-error-wrapping.md).
func TestStdDifferentialErrors(t *testing.T) {
	nums := []string{"", "1", "-7", "x", "12x", "9223372036854775808", "-9223372036854775809", "1e400", "1.5", "nan", "true", "maybe"}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(dir, "missing"), filepath.Join(dir, "file"), filepath.Join(dir, "file", "sub"), dir}
	sentinels := []error{strconv.ErrSyntax, strconv.ErrRange, os.ErrNotExist, os.ErrExist, os.ErrPermission}
	var want strings.Builder
	report := func(err error) {
		w := fmt.Errorf("level 2: %w", &diffWrap{"level 1", err})
		fmt.Fprintln(&want, w)
		for _, s := range sentinels {
			fmt.Fprint(&want, errors.Is(w, s), " ")
		}
		fmt.Fprintln(&want)
		depth := 0
		for r := errors.Unwrap(w); r != nil; r = errors.Unwrap(r) {
			depth++
			fmt.Fprintf(&want, " %d %v\n", depth, r)
		}
	}
	for _, n := range nums {
		_, err := strconv.Atoi(n)
		report(err)
		_, err = strconv.ParseFloat(n, 64)
		report(err)
		_, err = strconv.ParseBool(n)
		report(err)
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err == nil {
			f.Close()
		}
		report(err)
		f, err = os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			os.Remove(p)
		}
		report(err)
	}
	src := `package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

type wrap struct {
	msg string
	err error
}

func (w ref[wrap]) Error() string {
	if w.err == nil {
		return w.msg + ": <nil>"
	}
	return w.msg + ": " + w.err.Error()
}
func (w ref[wrap]) Unwrap() ref[error] { return &w.err }

func report(err error) {
	w := fmt.Errorf("level 2: %w", &wrap{"level 1", err})
	fmt.Println(w)
	fmt.Println(errors.Is(&w, &strconv.ErrSyntax), errors.Is(&w, &strconv.ErrRange), errors.Is(&w, &os.ErrNotExist), errors.Is(&w, &os.ErrExist), errors.Is(&w, &os.ErrPermission), "")
	depth := 0
	for r := errors.Unwrap(&w); !(*r == nil); r = errors.Unwrap(r) {
		depth++
		fmt.Printf(" %d %v\n", depth, r)
	}
}

func main() {
	nums := []string{
` + goList(nums) + `	}
	paths := []string{
` + goList(paths) + `	}
	for i := range nums {
		_, err := strconv.Atoi(&nums[i])
		report(err)
		_, err = strconv.ParseFloat(&nums[i], 64)
		report(err)
		_, err = strconv.ParseBool(&nums[i])
		report(err)
	}
	for i := range paths {
		f, err := os.Open(&paths[i])
		if err == nil {
			f.Close()
		}
		report(err)
		g, err2 := os.OpenFile(&paths[i], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err2 == nil {
			g.Close()
			os.Remove(&paths[i])
		}
		report(err2)
	}
}
`
	diffRun(t, src, want.String())
}

type diffWrap struct {
	msg string
	err error
}

func (w *diffWrap) Error() string {
	if w.err == nil {
		return w.msg + ": <nil>"
	}
	return w.msg + ": " + w.err.Error()
}
func (w *diffWrap) Unwrap() error { return w.err }

// TestStdDifferentialPath compares path and path/filepath (docs/design/
// 0036-files-processes.md decision 2) and io/fs.FileMode's String with Go
// on edge cases and seeded random paths, patterns and modes.
func TestStdDifferentialPath(t *testing.T) {
	r := rand.New(rand.NewSource(36))
	paths := []string{"", ".", "..", "/", "//", "///", "a", "/a", "a/", "a/b", "/a/b/", "a//b", "a/./b", "a/../b", "../a", "/../a", "a/b/../../..",
		"./", "x.go", ".hidden", "a.b.c", "a/b.", "/.", "abc/def/../../..", "é/ü.txt", "a/b/c/./../../g", "//a//b//", "a:b", ":a::b:"}
	pieces := []string{"a", "b", "..", ".", "/", "//", "x.go", ".h", "é", "c.d", ":", "ab"}
	for i := 0; i < 150; i++ {
		var b strings.Builder
		for k := r.Intn(8); k > 0; k-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		paths = append(paths, b.String())
	}
	pats := []string{"", "*", "a*", "*b", "a?c", "?", "[a-c]", "[^a]", "[!a]", "\\*", "[", "]", "a[", "[]", "[]a]", "[a-]", "[-a]", "[\\]]", "[é-ü]x", "*.go",
		"a/*", "*/b", "a\\", "[a", "*[", "a*b*c", "**", "a/?/c", "[\\", "[x-\\", "\xff", "[\xff]"}
	patPieces := []string{"*", "?", "[a-c]", "[^b]", "\\*", "a", "b", "/", ".go", "é", "["}
	for i := 0; i < 80; i++ {
		var b strings.Builder
		for k := r.Intn(5) + 1; k > 0; k-- {
			b.WriteString(patPieces[r.Intn(len(patPieces))])
		}
		pats = append(pats, b.String())
	}
	names := []string{"", "a", "abc", "a/b", "x.go", "a/c", "b", "*", "]", "é", "aXbYc", "a/b/c", "ab/c.go", "\xff", "-", "\\", "abc.go"}
	modes := []uint32{0, 0o644, 0o755, 0o777, 1 << 31, 1<<31 | 0o755, 1<<27 | 0o777, 1<<26 | 1<<21 | 0o600, 0xffffffff, 1 << 19}
	for i := 0; i < 40; i++ {
		modes = append(modes, r.Uint32())
	}
	var w strings.Builder
	for _, p := range paths {
		dir, file := path.Split(p)
		fmt.Fprintf(&w, "%q %q %q %q %q %q %v %q\n", path.Clean(p), path.Base(p), path.Dir(p), path.Ext(p), dir, file, path.IsAbs(p), filepath.SplitList(p))
		a, err := filepath.Abs(p)
		cwd, _ := os.Getwd()
		rel, _ := filepath.Rel(cwd, a)
		fmt.Fprintf(&w, "%q %v %q\n", path.Join(p, "x", p), err, rel)
	}
	for i := 0; i+1 < len(paths); i += 2 {
		rel, err := filepath.Rel(paths[i], paths[i+1])
		fmt.Fprintf(&w, "%q %v\n", rel, err)
		rel, err = filepath.Rel("/"+paths[i], "/"+paths[i+1])
		fmt.Fprintf(&w, "%q %v\n", rel, err)
	}
	for _, p := range pats {
		for _, n := range names {
			m, err := path.Match(p, n)
			fmt.Fprintf(&w, "%v %v ", m, err)
		}
		fmt.Fprintln(&w)
	}
	for _, m := range modes {
		fmt.Fprintln(&w, fs.FileMode(m).String(), fs.FileMode(m).IsDir(), fs.FileMode(m).IsRegular(), uint32(fs.FileMode(m).Perm()), uint32(fs.FileMode(m).Type()))
	}
	var modeList strings.Builder
	for _, m := range modes {
		fmt.Fprintf(&modeList, "\t\t%d,\n", m)
	}
	src := `package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

func main() {
	paths := []string{
` + goList(paths) + `	}
	pats := []string{
` + goList(pats) + `	}
	names := []string{
` + goList(names) + `	}
	modes := []uint32{
` + modeList.String() + `	}
	for i := range paths {
		p := &paths[i]
		dir, file := path.Split(p)
		fmt.Printf("%q %q %q %q %q %q %v %q\n", path.Clean(p), path.Base(p), path.Dir(p), path.Ext(p), dir, file, path.IsAbs(p), filepath.SplitList(p))
		a, err := filepath.Abs(p)
		cwd, _ := os.Getwd()
		rel, _ := filepath.Rel(&cwd, &a)
		fmt.Printf("%q %v %q\n", path.Join(clone(*p), "x", clone(*p)), err, rel)
	}
	for i := 0; i+1 < len(paths); i += 2 {
		rel, err := filepath.Rel(&paths[i], &paths[i+1])
		fmt.Printf("%q %v\n", rel, err)
		a, b := "/"+paths[i], "/"+paths[i+1]
		rel, err = filepath.Rel(&a, &b)
		fmt.Printf("%q %v\n", rel, err)
	}
	for i := range pats {
		for j := range names {
			m, err := path.Match(&pats[i], &names[j])
			fmt.Printf("%v %v ", m, err)
		}
		fmt.Println()
	}
	for _, m := range modes {
		fmt.Println(fs.FileMode(m).String(), fs.FileMode(m).IsDir(), fs.FileMode(m).IsRegular(), uint32(fs.FileMode(m).Perm()), uint32(fs.FileMode(m).Type()))
	}
}
`
	diffRun(t, src, w.String())
}

// diffFailWriter accepts one byte per Write and then fails (the Go side
// of TestStdDifferentialIOTest's failing writer).
type diffFailWriter struct{}

func (diffFailWriter) Write(p []byte) (int, error) { return 1, errors.New("disk full") }

// goReads is the Go side of the reads function in
// TestStdDifferentialIOTest: up to 8 Read calls of size bytes.
func goReads(w io.Writer, name string, r io.Reader, size int) {
	buf := make([]byte, size)
	for i := 0; i < 8; i++ {
		n, err := r.Read(buf)
		fmt.Fprintf(w, "%s %d %v %q\n", name, n, err, buf[:n])
		if err == io.EOF {
			break
		}
	}
}

// TestStdDifferentialIOTest compares testing/iotest's readers, writer
// and TestReader with Go's (M52 T9).
func TestStdDifferentialIOTest(t *testing.T) {
	ins := []string{"", "a", "hello, world", "é世\xff", strings.Repeat("xyz", 400)}
	var w strings.Builder
	for _, s := range ins {
		goReads(&w, "one", iotest.OneByteReader(strings.NewReader(s)), 4)
		goReads(&w, "half", iotest.HalfReader(strings.NewReader(s)), 7)
		goReads(&w, "dataerr", iotest.DataErrReader(strings.NewReader(s)), 5)
		goReads(&w, "dataerr", iotest.DataErrReader(iotest.OneByteReader(strings.NewReader(s))), 5)
		goReads(&w, "timeout", iotest.TimeoutReader(strings.NewReader(s)), 3)
		fmt.Fprintln(&w, iotest.TestReader(strings.NewReader(s), []byte(s)))
		fmt.Fprintln(&w, iotest.TestReader(iotest.HalfReader(strings.NewReader(s)), []byte(s)))
		fmt.Fprintln(&w, iotest.TestReader(iotest.OneByteReader(strings.NewReader(s)), []byte(s+"!")))
		fmt.Fprintln(&w, iotest.TestReader(iotest.TimeoutReader(strings.NewReader(s)), []byte(s)))
		fmt.Fprintln(&w, iotest.TestReader(iotest.ErrReader(errors.New("custom")), []byte(s)))
	}
	buf := make([]byte, 4)
	e := iotest.ErrReader(errors.New("custom"))
	n, err := e.Read(buf)
	n2, err2 := e.Read(buf)
	fmt.Fprintln(&w, n, err, n2, err2, err == err2)
	e = iotest.ErrReader(io.EOF)
	n, err = e.Read(buf)
	fmt.Fprintln(&w, n, err, err == io.EOF)
	e = iotest.ErrReader(nil)
	n, err = e.Read(buf)
	n2, err2 = e.Read(buf)
	fmt.Fprintln(&w, n, err, n2, err2)
	fmt.Fprintln(&w, iotest.ErrTimeout)
	for _, lim := range []int64{-1, 0, 3, 5, 10} {
		var sink bytes.Buffer
		tw := iotest.TruncateWriter(&sink, lim)
		for _, s := range []string{"abc", "defg", "", "hij"} {
			n, err := tw.Write([]byte(s))
			fmt.Fprint(&w, n, " ", err, " ")
		}
		fmt.Fprintf(&w, "%q\n", sink.String())
	}
	n, err = iotest.TruncateWriter(diffFailWriter{}, 10).Write([]byte("abc"))
	fmt.Fprintln(&w, n, err)
	n, err = iotest.TruncateWriter(diffFailWriter{}, 0).Write([]byte("abc"))
	fmt.Fprintln(&w, n, err)

	src := `package main

import (
	"errors"
	"fmt"
	"io"
	"testing/fstest"
	"testing/iotest"
)

// strReader is strings.Reader's Read.
type strReader struct {
	data string
	pos  mutex[int]
}

func newReader(s ref[string]) strReader { return strReader{data: clone(*s)} }

func (c ref[strReader]) Read(p mutview[byte]) (int, error) {
	g := c.pos.Lock()
	pos := *g
	if pos >= len(c.data) {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && pos+n < len(c.data) {
		p[n] = c.data[pos+n]
		n++
	}
	*g = pos + n
	return n, nil
}

type sink struct {
	out mutex[[]byte]
}

func (s ref[sink]) Write(p view[byte]) (int, error) {
	g := s.out.Lock()
	*g = append(*g, p...)
	return len(p), nil
}

type failWriter struct{}

func (f ref[failWriter]) Write(p view[byte]) (int, error) { return 1, errors.New("disk full") }

func reads(name ref[string], r ref[io.Reader], size int) {
	buf := make([]byte, size)
	for i := 0; i < 8; i++ {
		n, err := r.Read(mut(buf[:]))
		isEOF := err == io.EOF
		fmt.Printf("%s %d %v %q\n", *name, n, err, buf[:n])
		if isEOF {
			break
		}
	}
}

func main() {
	ins := []string{
` + goList(ins) + `	}
	for i := range ins {
		s := &ins[i]
		r1 := newReader(s)
		o := iotest.OneByteReader(&r1)
		reads(&"one", &o, 4)
		r2 := newReader(s)
		h := iotest.HalfReader(&r2)
		reads(&"half", &h, 7)
		r3 := newReader(s)
		d := iotest.DataErrReader(&r3)
		reads(&"dataerr", &d, 5)
		r4 := newReader(s)
		o4 := iotest.OneByteReader(&r4)
		d4 := iotest.DataErrReader(&o4)
		reads(&"dataerr", &d4, 5)
		r5 := newReader(s)
		tr := iotest.TimeoutReader(&r5)
		reads(&"timeout", &tr, 3)
		content := []byte(*s)
		r6 := newReader(s)
		fmt.Println(iotest.TestReader(&r6, content[:]))
		r7 := newReader(s)
		h7 := iotest.HalfReader(&r7)
		fmt.Println(iotest.TestReader(&h7, content[:]))
		r8 := newReader(s)
		o8 := iotest.OneByteReader(&r8)
		bang := []byte(*s + "!")
		fmt.Println(iotest.TestReader(&o8, bang[:]))
		r9 := newReader(s)
		t9 := iotest.TimeoutReader(&r9)
		fmt.Println(iotest.TestReader(&t9, content[:]))
		e10 := iotest.ErrReader(errors.New("custom"))
		fmt.Println(iotest.TestReader(&e10, content[:]))
	}
	buf := make([]byte, 4)
	e := iotest.ErrReader(errors.New("custom"))
	n, err := e.Read(mut(buf[:]))
	n2, err2 := e.Read(mut(buf[:]))
	same := err == err2
	fmt.Println(n, err, n2, err2, same)
	e2 := iotest.ErrReader(io.EOF)
	n, err = e2.Read(mut(buf[:]))
	same = err == io.EOF
	fmt.Println(n, err, same)
	e3 := iotest.ErrReader(nil)
	n, err = e3.Read(mut(buf[:]))
	n2, err2 = e3.Read(mut(buf[:]))
	fmt.Println(n, err, n2, err2)
	fmt.Println(iotest.ErrTimeout)
	for _, lim := range []int64{-1, 0, 3, 5, 10} {
		var k sink
		tw := iotest.TruncateWriter(&k, lim)
		parts := []string{"abc", "defg", "", "hij"}
		for j := range parts {
			b := []byte(parts[j])
			n, err := tw.Write(b[:])
			fmt.Print(n, " ", err, " ")
		}
		g := k.out.Lock()
		fmt.Printf("%q\n", *g)
		g.Unlock()
	}
	var fw failWriter
	abc := []byte("abc")
	t1 := iotest.TruncateWriter(&fw, 10)
	n, err = t1.Write(abc[:])
	fmt.Println(n, err)
	t2 := iotest.TruncateWriter(&fw, 0)
	n, err = t2.Write(abc[:])
	fmt.Println(n, err)
}
`
	diffRun(t, src, w.String())
}

// diffLiarFS is a broken file system: ReadFile lies and ReadDir drops
// the first entry and reverses the rest (TestStdDifferentialFSTest).
type diffLiarFS struct{ m fstest.MapFS }

func (l diffLiarFS) Open(name string) (fs.File, error)    { return l.m.Open(name) }
func (l diffLiarFS) ReadFile(name string) ([]byte, error) { return []byte("lie"), nil }
func (l diffLiarFS) ReadDir(name string) ([]fs.DirEntry, error) {
	list, err := l.m.ReadDir(name)
	var out []fs.DirEntry
	for i := len(list) - 1; i >= 1; i-- {
		out = append(out, list[i])
	}
	return out, err
}

// goShowFS is the Go side of the show function in
// TestStdDifferentialFSTest.
func goShowFS(w io.Writer, m fstest.MapFS, name string) {
	fmt.Fprintf(w, "%q valid=%v\n", name, fs.ValidPath(name))
	f, err := m.Open(name)
	if err != nil {
		fmt.Fprintln(w, "open:", err)
	} else {
		info, err := f.Stat()
		fmt.Fprintln(w, "stat:", fs.FormatFileInfo(info), err)
		buf := make([]byte, 4)
		for i := 0; i < 5; i++ {
			n, err := f.Read(buf)
			fmt.Fprintf(w, "read: %d %v %q\n", n, err, buf[:n])
			if err != nil {
				break
			}
		}
		if d, ok := f.(fs.ReadDirFile); ok {
			list, err := d.ReadDir(2)
			for _, e := range list {
				fmt.Fprintln(w, "entry:", fs.FormatDirEntry(e))
			}
			fmt.Fprintln(w, len(list), err)
			list, err = d.ReadDir(-1)
			for _, e := range list {
				fmt.Fprintln(w, "entry:", fs.FormatDirEntry(e))
			}
			fmt.Fprintln(w, len(list), err)
			list, err = d.ReadDir(1)
			fmt.Fprintln(w, len(list), err)
		}
		fmt.Fprintln(w, f.Close())
	}
	data, err := m.ReadFile(name)
	fmt.Fprintf(w, "readfile: %q %v\n", data, err)
	data, err = fs.ReadFile(m, name)
	fmt.Fprintf(w, "fs.readfile: %q %v\n", data, err)
	if info, err := m.Stat(name); err != nil {
		fmt.Fprintln(w, "stat:", err)
	} else {
		fmt.Fprintln(w, "stat:", fs.FormatFileInfo(info))
	}
	if info, err := fs.Stat(m, name); err != nil {
		fmt.Fprintln(w, "fs.stat:", err)
	} else {
		fmt.Fprintln(w, "fs.stat:", fs.FormatFileInfo(info))
	}
	list, err := m.ReadDir(name)
	for _, e := range list {
		fmt.Fprintln(w, "readdir:", fs.FormatDirEntry(e))
	}
	fmt.Fprintln(w, len(list), err)
	list, err = fs.ReadDir(m, name)
	fmt.Fprintln(w, "fs.readdir:", len(list), err)
}

// TestStdDifferentialFSTest compares testing/fstest's MapFS (Open, Read,
// Stat, ReadFile, ReadDir, fs.WalkDir) and TestFS with Go's (M52 T9).
func TestStdDifferentialFSTest(t *testing.T) {
	jan := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	may := time.Date(2023, 5, 6, 7, 8, 9, 0, time.UTC)
	m := fstest.MapFS{
		"hello.txt":     {Data: []byte("hello, world\n"), Mode: 0o644, ModTime: jan},
		"dir/a.txt":     {Data: []byte("a")},
		"dir/sub/b.txt": {Data: []byte("bb"), Mode: 0o600},
		"empty":         {Mode: fs.ModeDir | 0o755, ModTime: may},
		"z/deep/er/f":   {Data: []byte(strings.Repeat("0123456789", 30))},
		"exe":           {Data: []byte("#!"), Mode: 0o755},
		"dir/sub":       {Mode: fs.ModeDir | 0o700, ModTime: jan},
	}
	names := []string{".", "hello.txt", "dir", "dir/sub", "dir/sub/b.txt", "empty", "z", "z/deep", "z/deep/er/f", "exe",
		"nope", "dir/nope", "/abs", "dir/", "./hello.txt", "dir//a.txt", "dir/../dir", "hello.txt/x", "", "di", "dir/sub/b.txt/"}
	var w strings.Builder
	for _, name := range names {
		goShowFS(&w, m, name)
	}
	walk := func(root string, skip string) {
		err := fs.WalkDir(m, root, func(path string, d fs.DirEntry, err error) error {
			if d == nil {
				fmt.Fprintln(&w, "walk:", path, err)
				return nil
			}
			fmt.Fprintln(&w, "walk:", path, fs.FormatDirEntry(d), err)
			if path == skip {
				return fs.SkipDir
			}
			return nil
		})
		fmt.Fprintln(&w, "walk end:", err)
	}
	walk(".", "")
	walk("dir", "")
	walk(".", "dir/sub")
	walk(".", "exe")
	walk("nope", "")
	walk("hello.txt", "")
	many := fstest.MapFS{}
	for i := 0; i < 20; i++ {
		many[fmt.Sprintf("f%02d", i)] = &fstest.MapFile{Data: []byte{byte('a' + i)}}
	}
	report := func(err error) { fmt.Fprintf(&w, "TestFS: %v\n--\n", err) }
	report(fstest.TestFS(m, "hello.txt", "dir/sub/b.txt", "empty", "z/deep/er/f"))
	report(fstest.TestFS(m, "hello.txt", "missing.txt", "dir/x"))
	report(fstest.TestFS(m))
	report(fstest.TestFS(fstest.MapFS{}))
	report(fstest.TestFS(fstest.MapFS{}, "a"))
	report(fstest.TestFS(many))
	report(fstest.TestFS(fstest.MapFS{"a//b": {Data: []byte("x")}, "c\\d": {}, "e": {}}))
	report(fstest.TestFS(fstest.MapFS{"x": {Data: []byte("file")}, "x/y": {Data: []byte("hidden")}}, "x", "x/y"))
	report(fstest.TestFS(fstest.MapFS{"d": {Mode: fs.ModeDir, Data: []byte("zz")}}, "d"))
	report(fstest.TestFS(diffLiarFS{fstest.MapFS{"a": {Data: []byte("x")}, "b": {Data: []byte("y")}, "d/c": {Data: []byte("z")}}}))

	src := `package main

import (
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"
	"time"
)

func newFS() fstest.MapFS {
	jan := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	may := time.Date(2023, 5, 6, 7, 8, 9, 0, time.UTC)
	return fstest.MapFS{
		"hello.txt":     &fstest.MapFile{Data: []byte("hello, world\n"), Mode: 0o644, ModTime: clone(jan)},
		"dir/a.txt":     &fstest.MapFile{Data: []byte("a")},
		"dir/sub/b.txt": &fstest.MapFile{Data: []byte("bb"), Mode: 0o600},
		"empty":         &fstest.MapFile{Mode: fs.ModeDir | 0o755, ModTime: may},
		"z/deep/er/f":   &fstest.MapFile{Data: []byte(strings.Repeat(&"0123456789", 30))},
		"exe":           &fstest.MapFile{Data: []byte("#!"), Mode: 0o755},
		"dir/sub":       &fstest.MapFile{Mode: fs.ModeDir | 0o700, ModTime: jan},
	}
}

func show(m ref[fstest.MapFS], name ref[string]) {
	fmt.Printf("%q valid=%v\n", *name, fs.ValidPath(name))
	f, err := m.Open(name)
	if err != nil {
		fmt.Println("open:", err)
	} else {
		info, err := f.Stat()
		fmt.Println("stat:", fs.FormatFileInfo(&info), err)
		buf := make([]byte, 4)
		for i := 0; i < 5; i++ {
			n, err := f.Read(mut(buf[:]))
			stop := err != nil
			fmt.Printf("read: %d %v %q\n", n, err, buf[:n])
			if stop {
				break
			}
		}
		if d, ok := f.(fs.ReadDirFile); ok {
			list, err := d.ReadDir(2)
			for i := range list {
				fmt.Println("entry:", fs.FormatDirEntry(&list[i]))
			}
			fmt.Println(len(list), err)
			list, err = d.ReadDir(-1)
			for i := range list {
				fmt.Println("entry:", fs.FormatDirEntry(&list[i]))
			}
			fmt.Println(len(list), err)
			list, err = d.ReadDir(1)
			fmt.Println(len(list), err)
		}
		fmt.Println(f.Close())
	}
	data, err := m.ReadFile(name)
	fmt.Printf("readfile: %q %v\n", data, err)
	data, err = fs.ReadFile(m, name)
	fmt.Printf("fs.readfile: %q %v\n", data, err)
	if info, err := m.Stat(name); err != nil {
		fmt.Println("stat:", err)
	} else {
		fmt.Println("stat:", fs.FormatFileInfo(&info))
	}
	if info, err := fs.Stat(m, name); err != nil {
		fmt.Println("fs.stat:", err)
	} else {
		fmt.Println("fs.stat:", fs.FormatFileInfo(&info))
	}
	list, err := m.ReadDir(name)
	for i := range list {
		fmt.Println("readdir:", fs.FormatDirEntry(&list[i]))
	}
	fmt.Println(len(list), err)
	list, err = fs.ReadDir(m, name)
	fmt.Println("fs.readdir:", len(list), err)
}

func walk(m ref[fstest.MapFS], root ref[string], skip ref[string]) {
	err := fs.WalkDir(m, root, func(path ref[string], d fs.DirEntry, err error) error {
		if d == nil {
			fmt.Println("walk:", *path, err)
			return nil
		}
		fmt.Println("walk:", *path, fs.FormatDirEntry(&d), err)
		if *path == *skip {
			return fs.SkipDir
		}
		return nil
	})
	fmt.Println("walk end:", err)
}

func report(err error) { fmt.Printf("TestFS: %v\n--\n", err) }

// liar is a broken file system: ReadFile lies and ReadDir drops the
// first entry and reverses the rest.
type liar struct {
	m fstest.MapFS
}

func (l ref[liar]) Open(name ref[string]) (fs.File, error)     { return l.m.Open(name) }
func (l ref[liar]) ReadFile(name ref[string]) ([]byte, error) { return []byte("lie"), nil }
func (l ref[liar]) ReadDir(name ref[string]) ([]fs.DirEntry, error) {
	list, err := l.m.ReadDir(name)
	var out []fs.DirEntry
	for i := len(list) - 1; i >= 1; i-- {
		out = append(out, take(list[i]))
	}
	return out, err
}

func main() {
	m := newFS()
	names := []string{
` + goList(names) + `	}
	for i := range names {
		show(&m, &names[i])
	}
	walk(&m, &".", &"")
	walk(&m, &"dir", &"")
	walk(&m, &".", &"dir/sub")
	walk(&m, &".", &"exe")
	walk(&m, &"nope", &"")
	walk(&m, &"hello.txt", &"")
	many := fstest.MapFS{}
	for i := 0; i < 20; i++ {
		many[fmt.Sprintf("f%02d", i)] = &fstest.MapFile{Data: []byte{byte('a' + i)}}
	}
	report(fstest.TestFS(&m, "hello.txt", "dir/sub/b.txt", "empty", "z/deep/er/f"))
	report(fstest.TestFS(&m, "hello.txt", "missing.txt", "dir/x"))
	report(fstest.TestFS(&m))
	e1 := fstest.MapFS{}
	report(fstest.TestFS(&e1))
	report(fstest.TestFS(&e1, "a"))
	report(fstest.TestFS(&many))
	bad := fstest.MapFS{"a//b": &fstest.MapFile{Data: []byte("x")}, "c\\d": &fstest.MapFile{}, "e": &fstest.MapFile{}}
	report(fstest.TestFS(&bad))
	hidden := fstest.MapFS{"x": &fstest.MapFile{Data: []byte("file")}, "x/y": &fstest.MapFile{Data: []byte("hidden")}}
	report(fstest.TestFS(&hidden, "x", "x/y"))
	dd := fstest.MapFS{"d": &fstest.MapFile{Mode: fs.ModeDir, Data: []byte("zz")}}
	report(fstest.TestFS(&dd, "d"))
	l := liar{m: fstest.MapFS{"a": &fstest.MapFile{Data: []byte("x")}, "b": &fstest.MapFile{Data: []byte("y")}, "d/c": &fstest.MapFile{Data: []byte("z")}}}
	report(fstest.TestFS(&l))
}
`
	diffRun(t, src, w.String())
}

// TestStdDifferentialReadPeek compares io.ReadAtLeast, io.ReadFull and
// bufio.Reader.Peek with Go's (M40 T7) over readers that return one
// byte or half the request per call.
func TestStdDifferentialReadPeek(t *testing.T) {
	ins := []string{"", "a", "hello", "hello, world", strings.Repeat("xyz", 10)}
	mins := []int{0, 1, 3, 5, 20}
	sizes := []int{16, 4096}
	peeks := []int{-1, 0, 3, 16, 20}
	var w strings.Builder
	for _, s := range ins {
		for _, min := range mins {
			buf := make([]byte, 5)
			n, err := io.ReadAtLeast(iotest.OneByteReader(strings.NewReader(s)), buf, min)
			fmt.Fprintf(&w, "atleast %d %d %v %q\n", min, n, err, buf[:n])
		}
		buf := make([]byte, 4)
		n, err := io.ReadFull(iotest.HalfReader(strings.NewReader(s)), buf)
		fmt.Fprintf(&w, "full %d %v %q\n", n, err, buf[:n])
		for _, size := range sizes {
			for _, k := range peeks {
				br := bufio.NewReaderSize(iotest.OneByteReader(strings.NewReader(s)), size)
				p, err := br.Peek(k)
				fmt.Fprintf(&w, "peek %d %d %v %q\n", size, k, err, string(p))
				c, err := br.ReadByte()
				fmt.Fprintf(&w, "byte %q %v\n", c, err)
			}
		}
	}
	src := `package main

import (
	"bufio"
	"fmt"
	"io"
	"testing/iotest"
)

// strReader is strings.Reader's Read.
type strReader struct {
	data string
	pos  mutex[int]
}

func newReader(s ref[string]) strReader { return strReader{data: clone(*s)} }

func (c ref[strReader]) Read(p mutview[byte]) (int, error) {
	g := c.pos.Lock()
	pos := *g
	if pos >= len(c.data) {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && pos+n < len(c.data) {
		p[n] = c.data[pos+n]
		n++
	}
	*g = pos + n
	return n, nil
}

func main() {
	ins := []string{
` + goList(ins) + `	}
	mins := []int{0, 1, 3, 5, 20}
	sizes := []int{16, 4096}
	peeks := []int{-1, 0, 3, 16, 20}
	for i := range ins {
		s := &ins[i]
		for _, min := range mins {
			buf := make([]byte, 5)
			r := newReader(s)
			o := iotest.OneByteReader(&r)
			n, err := io.ReadAtLeast(&o, mut(buf[:]), min)
			fmt.Printf("atleast %d %d %v %q\n", min, n, err, buf[:n])
		}
		buf := make([]byte, 4)
		r := newReader(s)
		h := iotest.HalfReader(&r)
		n, err := io.ReadFull(&h, mut(buf[:]))
		fmt.Printf("full %d %v %q\n", n, err, buf[:n])
		for _, size := range sizes {
			for _, k := range peeks {
				r := newReader(s)
				o := iotest.OneByteReader(&r)
				br := bufio.NewReaderSize(&o, size)
				p, err := br.Peek(k)
				fmt.Printf("peek %d %d %v %q\n", size, k, err, string(p))
				c, err2 := br.ReadByte()
				fmt.Printf("byte %q %v\n", c, err2)
			}
		}
	}
}
`
	diffRun(t, src, w.String())
}

// diffRec is the struct value type of TestStdDifferentialMaps.
type diffRec struct {
	Name string
	N    int
}

// TestStdDifferentialMaps: package maps (docs/design/0071-maps-rest.md):
// Keys, Values, All, Collect, Equal, Clone, Copy, Insert, DeleteFunc and
// EqualFunc over seeded random maps of int, string, []int and struct
// values, some of them nil.
func TestStdDifferentialMaps(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	keys := []string{"a", "b", "c", "d", "e", "f", "g"}
	type mcase struct {
		a, b map[string]int
		w    map[string]string
		s, u map[string][]int
		rs   map[string]diffRec
	}
	nilOr := func(n int) bool { return r.Intn(6) == 0 }
	var cases []mcase
	for i := 0; i < 40; i++ {
		var c mcase
		if !nilOr(i) {
			c.a = map[string]int{}
			for k := r.Intn(6); k > 0; k-- {
				c.a[keys[r.Intn(len(keys))]] = r.Intn(5)
			}
		}
		if i%3 == 0 {
			c.b = maps.Clone(c.a)
		} else if !nilOr(i) {
			c.b = map[string]int{}
			for k := r.Intn(6); k > 0; k-- {
				c.b[keys[r.Intn(len(keys))]] = r.Intn(5)
			}
		}
		if !nilOr(i) {
			c.w = map[string]string{}
			for k := r.Intn(5); k > 0; k-- {
				c.w[keys[r.Intn(len(keys))]] = keys[r.Intn(len(keys))] + "x"
			}
		}
		for _, p := range []*map[string][]int{&c.s, &c.u} {
			if nilOr(i) {
				continue
			}
			*p = map[string][]int{}
			for k := r.Intn(5); k > 0; k-- {
				var xs []int
				for j := r.Intn(4); j > 0; j-- {
					xs = append(xs, r.Intn(4))
				}
				(*p)[keys[r.Intn(len(keys))]] = xs
			}
		}
		if i%4 == 1 {
			c.u = maps.Clone(c.s)
		}
		if !nilOr(i) {
			c.rs = map[string]diffRec{}
			for k := r.Intn(5); k > 0; k-- {
				c.rs[keys[r.Intn(len(keys))]] = diffRec{keys[r.Intn(len(keys))], r.Intn(3)}
			}
		}
		cases = append(cases, c)
	}
	lit := func(m any) string {
		s := fmt.Sprintf("%#v", m)
		s = strings.ReplaceAll(s, "driver.diffRec", "Rec")
		return s
	}
	var calls strings.Builder
	for _, c := range cases {
		fmt.Fprintf(&calls, "\trun(%s, %s, %s, %s, %s, %s)\n", lit(c.a), lit(c.b), lit(c.w), lit(c.s), lit(c.u), lit(c.rs))
	}
	src := `package main

import (
	"fmt"
	"maps"
	"slices"
)

type Rec struct {
	Name string
	N    int
}

func run(a, b map[string]int, w map[string]string, s, u map[string][]int, rs map[string]Rec) {
	fmt.Println(slices.Sorted(maps.Keys(&a)), slices.Sorted(maps.Values(&a)), slices.Sorted(maps.Values(&w)))
	sum := 0
	for k, v := range maps.All(&a) {
		sum += len(k) * v
	}
	n := 0
	for _, xs := range maps.All(&s) {
		n += len(*xs)
	}
	fmt.Println(sum, n)
	c := maps.Collect(maps.All(&a))
	fmt.Println(c, maps.Equal(&a, &c), maps.Equal(&a, &b), maps.Equal(&w, &w))

	ac := maps.Clone(&a)
	if ac == nil {
		ac = map[string]int{}
	}
	ac["z"] = 9
	wc := maps.Clone(&w)
	sc := maps.Clone(&s)
	rc := maps.Clone(&rs)
	fmt.Println(a, ac, a == nil, maps.Clone(&a) == nil, wc, sc, rc, maps.Clone(&s) == nil)

	d := map[string]int{"q": 1}
	maps.Copy(mut(d), &b)
	maps.Copy(mut(d), &a)
	ds := map[string][]int{"q": {7}}
	maps.Copy(mut(ds), &u)
	maps.Copy(mut(ds), &s)
	dr := map[string]Rec{}
	maps.Copy(mut(dr), &rs)
	fmt.Println(d, ds, dr)

	e := map[string]int{"q": 2}
	maps.Insert(mut(e), maps.All(&b))
	es := map[string][]int{}
	maps.Insert(mut(es), maps.All(&s))
	ew := map[string]string{}
	maps.Insert(mut(ew), maps.All(&w))
	fmt.Println(e, es, ew)

	maps.DeleteFunc(mut(ac), func(k string, v int) bool { return v%2 == 0 })
	maps.DeleteFunc(mut(wc), func(k string, v ref[string]) bool { return k < "c" || *v > "dx" })
	maps.DeleteFunc(mut(sc), func(k string, v ref[[]int]) bool { return len(*v) > 1 })
	maps.DeleteFunc(mut(rc), func(k string, v ref[Rec]) bool { return v.N > 0 })
	maps.DeleteFunc(mut(a), func(k string, v int) bool { return true })
	fmt.Println(ac, wc, sc, rc, a, len(a))

	fmt.Println(maps.EqualFunc(&b, &c, func(x int, y int) bool { return x == y }),
		maps.EqualFunc(&b, &c, func(x int, y int) bool { return x%2 == y%2 }),
		maps.EqualFunc(&s, &u, func(x ref[[]int], y ref[[]int]) bool { return slices.Equal(x[:], y[:]) }),
		maps.EqualFunc(&b, &rs, func(x ref[int], y ref[Rec]) bool { return *x == y.N }),
		maps.EqualFunc(&w, &wc, func(x ref[string], y ref[string]) bool { return *x == *y }))
}

func main() {
` + calls.String() + `}
`
	var out strings.Builder
	for _, c := range cases {
		a, b, w, s, u, rs := maps.Clone(c.a), maps.Clone(c.b), maps.Clone(c.w), maps.Clone(c.s), maps.Clone(c.u), maps.Clone(c.rs)
		fmt.Fprintln(&out, slices.Sorted(maps.Keys(a)), slices.Sorted(maps.Values(a)), slices.Sorted(maps.Values(w)))
		sum, n := 0, 0
		for k, v := range maps.All(a) {
			sum += len(k) * v
		}
		for _, xs := range maps.All(s) {
			n += len(xs)
		}
		fmt.Fprintln(&out, sum, n)
		cc := maps.Collect(maps.All(a))
		fmt.Fprintln(&out, cc, maps.Equal(a, cc), maps.Equal(a, b), maps.Equal(w, w))

		ac := maps.Clone(a)
		if ac == nil {
			ac = map[string]int{}
		}
		ac["z"] = 9
		wc, sc, rc := maps.Clone(w), maps.Clone(s), maps.Clone(rs)
		fmt.Fprintln(&out, a, ac, a == nil, maps.Clone(a) == nil, wc, sc, rc, maps.Clone(s) == nil)

		d := map[string]int{"q": 1}
		maps.Copy(d, b)
		maps.Copy(d, a)
		ds := map[string][]int{"q": {7}}
		maps.Copy(ds, u)
		maps.Copy(ds, s)
		dr := map[string]diffRec{}
		maps.Copy(dr, rs)
		fmt.Fprintln(&out, d, ds, strings.ReplaceAll(fmt.Sprint(dr), "driver.", ""))

		e := map[string]int{"q": 2}
		maps.Insert(e, maps.All(b))
		es := map[string][]int{}
		maps.Insert(es, maps.All(s))
		ew := map[string]string{}
		maps.Insert(ew, maps.All(w))
		fmt.Fprintln(&out, e, es, ew)

		maps.DeleteFunc(ac, func(k string, v int) bool { return v%2 == 0 })
		maps.DeleteFunc(wc, func(k string, v string) bool { return k < "c" || v > "dx" })
		maps.DeleteFunc(sc, func(k string, v []int) bool { return len(v) > 1 })
		maps.DeleteFunc(rc, func(k string, v diffRec) bool { return v.N > 0 })
		maps.DeleteFunc(a, func(k string, v int) bool { return true })
		fmt.Fprintln(&out, ac, wc, sc, rc, a, len(a))

		fmt.Fprintln(&out, maps.EqualFunc(b, cc, func(x, y int) bool { return x == y }),
			maps.EqualFunc(b, cc, func(x, y int) bool { return x%2 == y%2 }),
			maps.EqualFunc(s, u, func(x, y []int) bool { return slices.Equal(x, y) }),
			maps.EqualFunc(b, rs, func(x int, y diffRec) bool { return x == y.N }),
			maps.EqualFunc(w, wc, func(x, y string) bool { return x == y }))
	}
	diffRun(t, src, out.String())
}
