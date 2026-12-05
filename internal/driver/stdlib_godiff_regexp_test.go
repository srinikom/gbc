package driver_test

import (
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// TestStdDifferentialRegexp: regexp and regexp/syntax (M41 T4) compared
// with Go: about 80 patterns (Perl and POSIX syntax, captures, named
// groups, Unicode classes and scripts, case folding, empty-width
// assertions, one-pass, backtracker and NFA programs, compile errors)
// against about 30 inputs (ASCII, UTF-8, invalid UTF-8, newlines)
// through every Find*, FindAll* (n = -1, 0, 1, 2), Split, ReplaceAll*,
// Expand and LiteralPrefix method, then 60 kB inputs (the NFA) with
// Longest, and the package functions.
func TestStdDifferentialRegexp(t *testing.T) {
	src := `package main

import (
	"fmt"
	"regexp"
	"strings"
)

var pats = []string{
	"a", "abc", "a|b|c", "abc|abd|aef|bcx|bcy", "[a-z]+", "(a)(b)?", "(?P<name>x+)y*?",
	"a{2,5}", "a{3,}", "x{0}", "(a){0}", "(?i)hello", "\\d+\\s\\w", "[[:alpha:]]+", "\\pL+", "\\p{Greek}+",
	"\\P{Han}", "^foo$", "(?m)^a$", "(?s).", ".", "\\bword\\B", "[^a-c]", "[\\d\\-x]", "a+b+|a+c+",
	"(?:ab)*", "((a)|(b))+", "[Δδ]", "\\Qa.b\\E", "x*", "a*?", "(a*)+", "(a+|b+)*c", "(|a)", "x*y*z*",
	"(a|ab)(c|bcd)(d*)", "\\b", "\\B", "$", "^", "(?m)$", "(?U)a+", "é+", "(foo|foobar)", "p([a-z]+)ch",
	"(?P<first>\\w+)\\s(?P<last>\\w+)", "(\\w+)@(\\w+)\\.com", "[[:^space:]]+", "(?i)ΣΑΣ", "\\x{65e5}",
	"[a-c]|[d-f]|g", "(?:a|ab)(?:c|bcd)", "(a?)((ab)?)(b?)", "\\A\\z", "(?s)a.*b", "[^\\n]+$",
	"[a-z]{20,30}", "(\\w+\\s*){3}x", "^abc", "^(?:a|b)c$", "^(a+)(b*)$", "^(?i)ab", "^\\d{3}-\\d+", "^x*y$",
	"^(a|bc)*d$", "^.*$", "^[^a]*a", "^(?:ab|cd)+$", "^(\\w+)\\s(\\w+)$",
	// compile errors
	"a**", "(", ")", "[z-a]", "\\p{Foo}", "x{1001}", "\\8", "(?P<n>a)(?P<n>b)", "a{2}{3}{4}{5}{6}{7}",
	"[[:foo:]]", "\\C", "(?i", "*",
}

var inputs = []string{
	"", "a", "abc", "aaaaab", "hello HELLO", "12 x 345\ty", "foo", "a\na\n", "word wordy",
	"abcd", "ababab", "xyzzy", "aab aac", "αβγ abc δ", "ééé", "foobar foo", "peach punch pinch",
	"abcbcd", "\xff\xfeab", "ba", "aaa", "  \n ", "John Smith", "bob@example.com al@x.com",
	"σας ΣΑΣ", "日本語", "ab", "a.b a-b", "x y z x",
}

func show(re *regexp.Regexp, in string) {
	b := []byte(in)
	fmt.Println(" ", re.MatchString(in), re.Match(b))
	fmt.Printf("  %q %v %q %v\n", re.FindString(in), re.FindStringIndex(in), re.Find(b), re.FindIndex(b))
	fmt.Printf("  %q %v\n", re.FindStringSubmatch(in), re.FindStringSubmatchIndex(in))
	fmt.Printf("  %q %v\n", re.FindSubmatch(b), re.FindSubmatchIndex(b))
	for _, n := range []int{-1, 0, 1, 2} {
		fmt.Printf("  %d %q %v\n", n, re.FindAllString(in, n), re.FindAllStringIndex(in, n))
		fmt.Printf("  %d %q %v\n", n, re.FindAll(b, n), re.FindAllIndex(b, n))
		fmt.Printf("  %d %q %v\n", n, re.FindAllStringSubmatch(in, n), re.FindAllStringSubmatchIndex(in, n))
		fmt.Printf("  %d %q %v\n", n, re.FindAllSubmatch(b, n), re.FindAllSubmatchIndex(b, n))
		fmt.Printf("  %d %q\n", n, re.Split(in, n))
	}
	fmt.Printf("  %q\n", re.ReplaceAllString(in, "<$0|$1|${name}|$$|$9|${1}x|$x>"))
	fmt.Printf("  %q\n", re.ReplaceAllLiteralString(in, "[$1]"))
	fmt.Printf("  %q\n", re.ReplaceAllStringFunc(in, strings.ToUpper))
	fmt.Printf("  %q\n", re.ReplaceAll(b, []byte("($1)")))
	fmt.Printf("  %q\n", re.ReplaceAllLiteral(b, []byte("($1)")))
	fmt.Printf("  %q\n", re.ReplaceAllFunc(b, func(m []byte) []byte { return []byte(fmt.Sprintf("{%d}", len(m))) }))
	if m := re.FindStringSubmatchIndex(in); m != nil {
		fmt.Printf("  %q\n", re.ExpandString(nil, "$1-$name-${last}-$0", in, m))
		fmt.Printf("  %q\n", re.Expand([]byte("pre:"), []byte("$1/$2"), b, m))
	}
}

func compile(p string, posix bool) {
	var re *regexp.Regexp
	var err error
	if posix {
		re, err = regexp.CompilePOSIX(p)
	} else {
		re, err = regexp.Compile(p)
	}
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	pre, complete := re.LiteralPrefix()
	fmt.Printf("%s %d %q %d %q %v\n", re.String(), re.NumSubexp(), re.SubexpNames(), re.SubexpIndex("name"), pre, complete)
	for _, in := range inputs {
		show(re, in)
	}
}

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func main() {
	for _, p := range pats {
		fmt.Printf("== %q\n", p)
		compile(p, false)
		fmt.Printf("== POSIX %q\n", p)
		compile(p, true)
	}

	// Longer inputs: the NFA (the backtracker takes short ones).
	r := rng{88172645463325252}
	const alpha = "abcxyz \nfoé1_."
	var sb strings.Builder
	for i := 0; i < 60000; i++ {
		sb.WriteByte(alpha[r.next()%uint64(len(alpha))])
	}
	long := sb.String()
	for _, p := range []string{"a+b", "(x|y)+z", "\\bfoo\\w*", "(?m)^.{3}$", "[a-z]{20,30}", "(\\w+\\s*){3}x", "o\\x{a9}", "(a|b)*c(a|b)*"} {
		re := regexp.MustCompile(p)
		all := re.FindAllStringSubmatchIndex(long, -1)
		sum := 0
		for _, m := range all {
			for _, x := range m {
				sum = sum*31 + x
			}
		}
		fmt.Println(p, len(all), sum, len(re.ReplaceAllString(long, "<$1>")), len(re.Split(long, -1)))
		re.Longest()
		fmt.Println(" longest", re.FindStringSubmatchIndex(long), len(re.FindAllString(long, -1)))
	}

	ok, err := regexp.MatchString("p([a-z]+)ch", "peach")
	fmt.Println(ok, err)
	ok, err = regexp.Match("(", []byte("x"))
	fmt.Println(ok, err)
	fmt.Println(regexp.QuoteMeta("Escaping $5 [a-z]+ \\.*?(){}|^"), regexp.QuoteMeta("plain"))
	fmt.Println(regexp.MustCompilePOSIX("a+|a+b").FindString("aab"))
}
`
	goDiffRun(t, src)
}

const regexpProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"
)

func answer(pat, in string, posix bool) {
	var re *regexp.Regexp
	var err error
	if posix {
		re, err = regexp.CompilePOSIX(pat)
	} else {
		re, err = regexp.Compile(pat)
	}
	if err != nil {
		fmt.Println(err)
		return
	}
	pre, complete := re.LiteralPrefix()
	fmt.Printf("%d %q %q %v %v\n", re.NumSubexp(), re.SubexpNames(), pre, complete, re.MatchString(in))
	fmt.Println(re.FindAllStringSubmatchIndex(in, -1))
	fmt.Printf("%q %q\n", re.ReplaceAllString(in, "<$1>"), re.Split(in, 3))
	fmt.Printf("%q\n", re.ReplaceAllStringFunc(in, strings.ToUpper))
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		pat, err1 := hex.DecodeString(f[0][1:])
		in, err2 := hex.DecodeString(f[1][1:])
		if err1 != nil || err2 != nil {
			fmt.Println(err1, err2)
			fmt.Println(".")
			continue
		}
		answer(string(pat), string(in), false)
		answer(string(pat), string(in), true)
		fmt.Println(".")
	}
}
`

func goRegexpAnswer(pat, in string) string {
	var b strings.Builder
	for _, posix := range []bool{false, true} {
		var re *regexp.Regexp
		var err error
		if posix {
			re, err = regexp.CompilePOSIX(pat)
		} else {
			re, err = regexp.Compile(pat)
		}
		if err != nil {
			fmt.Fprintln(&b, err)
			continue
		}
		pre, complete := re.LiteralPrefix()
		fmt.Fprintf(&b, "%d %q %q %v %v\n", re.NumSubexp(), re.SubexpNames(), pre, complete, re.MatchString(in))
		fmt.Fprintln(&b, re.FindAllStringSubmatchIndex(in, -1))
		fmt.Fprintf(&b, "%q %q\n", re.ReplaceAllString(in, "<$1>"), re.Split(in, 3))
		fmt.Fprintf(&b, "%q\n", re.ReplaceAllStringFunc(in, strings.ToUpper))
	}
	return b.String()
}

// FuzzRegexp: arbitrary patterns (mostly compile errors) and inputs
// through GBC's regexp, Perl and POSIX syntax, equal Go's: compile
// errors, LiteralPrefix, matches with submatches, ReplaceAllString,
// Split and ReplaceAllStringFunc (M41 T4). Run with go test
// ./internal/driver -run '^$' -fuzz FuzzRegexp.
func FuzzRegexp(f *testing.F) {
	for _, s := range [][2]string{{"a+", "caaab"}, {`(a|b)*c`, "abac"}, {`^(\w+)\s(\w+)$`, "John Smith"},
		{`(?i)σ+`, "ΣσςX"}, {`[^a-c]+|\bx`, "x\nab yx"}, {`(a*)*$`, "aa\xff"}, {`\pL{2,3}?`, "日本語abc"},
		{`(?m)^\d+$`, "1\n22\nx"}, {`x{2,}y|`, "xxxy"}, {`(`, ""}, {`^(?:ab|cd)+$`, "abcdab"}} {
		f.Add(s[0], s[1])
	}
	// built before fuzzing: the fuzzer treats an input taking more
	// than 10 s (the build) as a hang
	c := startCoproc(f, "regexp", regexpProg)
	f.Fuzz(func(t *testing.T, pat, in string) {
		if len(pat) > 300 || len(in) > 2000 {
			t.Skip() // keeps executions fast; long inputs are in TestStdDifferentialRegexp
		}
		// each field starts with h so that an empty one is not lost
		got := c.ask(t, "h"+hex.EncodeToString([]byte(pat))+" h"+hex.EncodeToString([]byte(in)))
		if want := goRegexpAnswer(pat, in); got != want {
			t.Errorf("pattern %q input %q:\ngbc:\n%s\ngo:\n%s", pat, in, got, want)
		}
	})
}
