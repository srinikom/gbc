package driver_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// TestStdDifferentialHTMLEscapers: html/template's contexts and escapers
// (M81 T3, docs/design/0080-html-template-expvar-suffixarray.md decision
// 7) against Go's. Go's escaper functions are unexported, so the
// package's files are compiled as package main on both sides: Go's own
// html/template files (GOROOT) with go build, and GBC's stdlib/gosrc
// html/template files (Go's source with recorded edits, as go run
// ./stdlib/lower lowers them) with gbc, each with a small adapter (Go:
// funcMap and the transitionFunc array; GBC: escapeArg, one argument at
// a time as the executor passes them, and the transition switch) and one
// shared main: every escaper (htmlEscaper, attrEscaper, rcdataEscaper,
// htmlNospaceEscaper, jsValEscaper, jsStrEscaper, jsTmplLitEscaper,
// jsRegexpEscaper, cssEscaper, cssValueFilter, urlEscaper,
// urlNormalizer, urlFilter, srcsetFilterAndEscaper, commentEscaper,
// htmlNameFilter, _eval_args_) over strings, Go's all-ASCII input, the
// content types, numbers, nil, pointers, structs, slices, maps,
// Stringers, errors, json.Marshalers (one failing) and several
// arguments; jsValEscaper over Go's TestJSValEscaper values, alone and
// nested; and the context transition function (Go's contextAfterText,
// copied into the shared main, over the transition switch) over every
// input of Go's TestEscapeText, each step's context printed. Output
// equal to Go's, under -leakcheck.
func TestStdDifferentialHTMLEscapers(t *testing.T) {
	root := repoRoot(t)
	goroot := strings.TrimSpace(goEnv(t, "GOROOT"))
	gbcFiles := map[string]string{"adapter.go": htmlescGBCAdapter, "main.go": htmlescMain}
	goFiles := map[string]string{"adapter.go": htmlescGoAdapter, "main.go": htmlescMain}
	pkgRe := regexp.MustCompile(`(?m)^package template$`)
	add := func(dst map[string]string, dir string) {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		sort.Strings(files)
		for _, f := range files {
			base := filepath.Base(f)
			if strings.HasSuffix(base, "_test.go") || base == "doc.go" {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			s := string(src)
			if strings.Contains(s, "internal/tmpltree\"") || base == "textfuncs.go" {
				continue // the escaper pass and the set (T4) need text/template's store
			}
			if !pkgRe.MatchString(s) {
				t.Fatalf("%s: no package template clause", f)
			}
			// "h" without "_": html_js.go would be for GOOS js
			dst["h"+base] = pkgRe.ReplaceAllString(s, "package main")
		}
	}
	add(gbcFiles, filepath.Join(root, "stdlib", "gosrc", "html", "template"))
	add(goFiles, filepath.Join(goroot, "src", "html", "template"))
	// internal/godebug is not importable outside the library: its two
	// settings at their defaults
	goFiles["hescape.go"] = strings.Replace(strings.Replace(goFiles["hescape.go"], "\t\"internal/godebug\"\n", "", 1), "godebug.New(", "newGodebug(", -1)
	goFiles["godebug.go"] = "package main\n\ntype godebugSetting struct{}\n\nfunc newGodebug(string) godebugSetting { return godebugSetting{} }\n\nfunc (godebugSetting) Value() string { return \"\" }\n\nfunc (godebugSetting) IncNonDefault() {}\n"
	goDiffRunPkg(t, gbcFiles, goFiles)
}

func goEnv(t *testing.T, key string) string {
	t.Helper()
	out, err := exec.Command("go", "env", key).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// goDiffRunPkg compiles the package main of gbcFiles with gbc and that
// of goFiles with go, runs both and compares their standard output, as
// goDiffRun does for one file.
func goDiffRunPkg(t *testing.T, gbcFiles, goFiles map[string]string) {
	t.Helper()
	dir := t.TempDir()
	write := func(sub string, files map[string]string) {
		d := filepath.Join(dir, sub)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, src := range files {
			if err := os.WriteFile(filepath.Join(d, name), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("gbc", gbcFiles)
	write("go", goFiles)
	// the directory, as gbc build does (its build constraints select
	// the gbc-tagged files over their !gbc twins)
	res := compileFixture([]string{filepath.Join(dir, "gbc")}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors (%s input):\n%s", res.Lang, res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	tsan := os.Getenv("GBC_SANITIZE") == "thread"
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: sanitize, TSan: tsan}); err != nil {
		t.Fatal(err)
	}
	got, _ := runProgErr(t, exe, dir, nil)
	goExe := filepath.Join(dir, "goprog")
	build := exec.Command("go", "build", "-o", goExe, ".")
	build.Dir = filepath.Join(dir, "go")
	build.Env = append(os.Environ(), "GO111MODULE=off", "GOFLAGS=")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	want, _ := runProgErr(t, goExe, dir, nil)
	if want == "" {
		t.Fatal("the program printed nothing")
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

// htmlescGoAdapter reaches Go's escapers through funcMap.
const htmlescGoAdapter = `package main

func call(name string, args ...any) string {
	return funcMap[name].(func(...any) string)(args...)
}

func transition(st state, c context, s []byte) (context, int) {
	return transitionFunc[st](c, s)
}

func mkErr(k ErrorCode, desc string) *Error {
	return &Error{ErrorCode: k, Description: desc}
}
`

// htmlescGBCAdapter passes the arguments one at a time, as GBC's
// executor does (escaper_gbc.go's Escape).
const htmlescGBCAdapter = `package main

func call(name string, args ...any) string {
	f := escFuncOf(name)
	var st escState
	for i := range args {
		escapeArg(f, args[i], i, len(args), &st)
	}
	return st.out
}

func transition(st state, c context, s []byte) (context, int) {
	return transitionFunc(st, c, s)
}

func mkErr(k ErrorCode, desc string) *Error {
	return errorf(k, "", 0, desc)
}
`

const htmlescMain = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"math"
	"strconv"
)

type point struct{ X, Y int }

type valStringer struct{ n int }

func (s valStringer) String() string { return "valStringer=" + strconv.Itoa(s.n) }

type ptrStringer struct{ n int }

func (s *ptrStringer) String() string { return "ptrStringer=" + strconv.Itoa(s.n) }

type errorer struct{ n int }

func (e *errorer) Error() string { return "error=" + strconv.Itoa(e.n) }

type marshaler struct{ v int }

func (m marshaler) MarshalJSON() ([]byte, error) { return []byte("{\"m\":" + strconv.Itoa(m.v) + "}"), nil }

type jsonErrType struct{}

func (e *jsonErrType) MarshalJSON() ([]byte, error) {
	return nil, errors.New("a */ b <script c </script d <!-- e <sCrIpT f </sCrIpT")
}

// badMarshaler is jsonErrType with a value receiver (GBC's
// encoding/json names the pointee's type in a pointer's MarshalerError).
type badMarshaler struct{}

func (badMarshaler) MarshalJSON() ([]byte, error) {
	return nil, errors.New("a */ b <script c </script d <!-- e <sCrIpT f </sCrIpT")
}

type emptyMarshaler struct{}

func (emptyMarshaler) MarshalJSON() ([]byte, error) { return []byte(""), nil }

type myInt int

type myString string

var escapers = []string{
	"_html_template_htmlescaper",
	"_html_template_attrescaper",
	"_html_template_rcdataescaper",
	"_html_template_nospaceescaper",
	"_html_template_jsvalescaper",
	"_html_template_jsstrescaper",
	"_html_template_jstmpllitescaper",
	"_html_template_jsregexpescaper",
	"_html_template_cssescaper",
	"_html_template_cssvaluefilter",
	"_html_template_urlescaper",
	"_html_template_urlnormalizer",
	"_html_template_urlfilter",
	"_html_template_srcsetescaper",
	"_html_template_commentescaper",
	"_html_template_htmlnamefilter",
	"_eval_args_",
}

const lower7 = "\x00\x01\x02\x03\x04\x05\x06\x07\x08\t\n\x0b\x0c\r\x0e\x0f" +
	"\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f" +
	" !\"#$%&'()*+,-./" +
	"0123456789:;<=>?" +
	"@ABCDEFGHIJKLMNO" +
	"PQRSTUVWXYZ[\\]^_" +
	"` + "`" + `abcdefghijklmno" +
	"pqrstuvwxyz{|}~\x7f" +
	"\u00A0\u0100\u2028\u2029\ufeff\U0001D11E"

var strs = []string{
	"", "plain", "a b", "<b>bold</b>", "<script>alert(\"x\")</script>", "a&b&amp;c", "'single' \"double\"",
	"\x00nul", "javascript:alert(1)", "JavaScript:x", "http://example.com/a b?c=d&e=f#g", "/path?q=a%20b%zz",
	"data:text/html,<b>", "mailto:x@y.z", "expression(alert(1))", "red", "#fff", "10px", "-moz-binding:x",
	"url(x)", "\\61 b", "é ü 世界", "\u2028\u2029", "</script", "<!--", "-->", "\u00a0nbsp", "${x}` + "`" + `",
	".*+?^$[](){}|/\\", "img.png 1x, other.png 2x", "javascript:x 1x, ok.png", " , a.png", "foo bar", "onclick",
	"style", "href", "x\ny\rz", "0", "-", "a/b", lower7,
}

func show(name string, args ...any) {
	fmt.Printf("%s %q\n", name, call(name, args...))
}

func main() {
	for _, e := range escapers {
		fmt.Println("--", e)
		for i := range strs {
			show(e, strs[i]+"")
		}
		show(e, HTML("<b>x</b> &amp; <i>"))
		show(e, HTMLAttr("title=\"x\" onclick=y"))
		show(e, CSS("color: red; background: url(x)"))
		show(e, JS("alert(1) && x < y"))
		show(e, JSStr("it\\'s \"q\""))
		show(e, URL("javascript:alert(1)?a=b c"))
		show(e, URL("http://x.y/a b?c=<d>"))
		show(e, Srcset("a.png 1x, javascript:b 2x"))
		show(e, myString("<named>"))
		show(e, 42)
		show(e, -3.5)
		show(e, true)
		show(e, nil)
		show(e, myInt(7))
		show(e, []int{1, 2, 3})
		show(e, map[string]int{"b": 2, "a": 1})
		show(e, point{1, 2})
		ps := new(string)
		*ps = "<ptr>"
		show(e, ps)
		show(e, valStringer{1})
		show(e, &valStringer{2})
		show(e, &errorer{4})
		show(e, marshaler{5})
		show(e, emptyMarshaler{})
		show(e, "a", "b")
		show(e, 1, 2)
		show(e, "a", 1, 2, "b")
		show(e, nil, nil)
		show(e, "x", nil, 3)
		show(e, HTML("<b>"), "<i>")
		if e != "_html_template_jsvalescaper" {
			// GBC: an any of a Go pointer reflects the pointee (0005), so
			// jsValEscaper cannot dereference past a pointer method set
			// here; the executor passes such values (T4)
			show(e, &ptrStringer{3})
			show(e, valStringer{8}, &errorer{9})
		}
	}
	fmt.Println("-- jsValEscaper (Go's TestJSValEscaper)")
	jsVals := []any{
		int(42), uint(42), int16(42), uint16(42), int32(-42), uint32(42), int16(-42), int64(-42), uint64(42),
		uint64(1) << 53, uint64(1)<<53 + 1, float32(1.0), float32(-1.0), float32(0.5), float32(-0.5),
		float32(1.0) / float32(256), float32(0), math.Copysign(0, -1), float64(1.0), float64(-1.0),
		float64(0.5), float64(-0.5), float64(0), "", "foo", "\r\n\u2028\u2029", "\t\x0b", point{1, 2},
		[]any{}, []any{42, "foo", nil}, []string{"<!--", "</script>", "-->"}, "<!--", "-->", "<![CDATA[",
		"]]>", "</script", "\U0001D11E", nil, math.Inf(1), math.NaN(),
		marshaler{5}, &marshaler{6}, badMarshaler{}, emptyMarshaler{}, valStringer{1},
	}
	for i := range jsVals {
		show("_html_template_jsvalescaper", jsVals[i:i+1]...)
	}
	fmt.Println("-- contexts (Go's TestEscapeText inputs)")
	for _, in := range escapeTextInputs {
		fmt.Printf("%q:", in)
		var c context
		s := []byte(in)
		for i := 0; i != len(s); {
			//gbc:clone
			c1, n := ctxAfter(c, s[i:])
			if n == 0 && c.state == c1.state {
				fmt.Print(" (stuck)")
				break
			}
			fmt.Printf(" %d %s", n, c1.String())
			c = c1
			i += n
		}
		fmt.Println()
	}
}

// ctxAfter is Go's contextAfterText (escape.go) over the adapter's
// transition and mkErr.
func ctxAfter(c context, s []byte) (context, int) {
	if c.delim == delimNone {
		//gbc:clone
		c1, i := tSpecialTagEnd(c, s)
		if i == 0 {
			return c1, 0
		}
		st := c.state
		return transition(st, c, s[:i])
	}
	i := bytes.IndexAny(s, delimEnds[c.delim])
	if i == -1 {
		i = len(s)
	}
	if c.delim == delimSpaceOrTagEnd {
		if j := bytes.IndexAny(s[:i], "\"'<=` + "`" + `"); j >= 0 {
			return context{
				state: stateError,
				err:   mkErr(ErrBadHTML, fmt.Sprintf("%q in unquoted attr: %q", s[j:j+1], s[:i])),
			}, len(s)
		}
	}
	if i == len(s) {
		u := []byte(html.UnescapeString(string(s)))
		for k := 0; k != len(u); {
			st := c.state
			//gbc:clone
			c1, i1 := transition(st, c, u[k:])
			c = c1
			k += i1
		}
		//gbc:clone
		return c, len(s)
	}
	element := c.element
	if c.state == stateAttr && c.element == elementScript && c.attr == attrScriptType && !isJSType(string(s[:i])) {
		element = elementNone
	}
	if c.delim != delimSpaceOrTagEnd {
		i++
	}
	return context{state: stateTag, element: element}, i
}

var escapeTextInputs = []string{
` + htmlescTextInputs + `}
`

// htmlescTextInputs are the inputs of Go 1.26.2's TestEscapeText
// (html/template/escape_test.go), as Go literals.
const htmlescTextInputs = "\t\"\",\n\t\"Hello, World!\",\n\t\"I <3 Ponies!\",\n\t\"<a\",\n\t\"<a \",\n\t\"<a>\",\n\t\"<a href\",\n\t\"<a on\",\n\t\"<a href \",\n\t\"<a style  =  \",\n\t\"<a href=\",\n\t\"<a href=x\",\n\t\"<a href=x \",\n\t\"<a href=>\",\n\t\"<a href=x>\",\n\t\"<a href ='\",\n\t\"<a href=''\",\n\t\"<a href= \\\"\",\n\t\"<a href=\\\"\\\"\",\n\t\"<a title=\\\"\",\n\t\"<a HREF='http:\",\n\t\"<a Href='/\",\n\t\"<a href='\\\"\",\n\t\"<a href=\\\"'\",\n\t\"<a href='&apos;\",\n\t\"<a href=\\\"&quot;\",\n\t\"<a href=\\\"&#34;\",\n\t\"<a href=&quot;\",\n\t\"<img alt=\\\"1\\\">\",\n\t\"<img alt=\\\"1>\\\"\",\n\t\"<img alt=\\\"1>\\\">\",\n\t\"<input checked type=\\\"checkbox\\\"\",\n\t\"<a onclick=\\\"\",\n\t\"<a onclick=\\\"//foo\",\n\t\"<a onclick='//\\n\",\n\t\"<a onclick='//\\r\\n\",\n\t\"<a onclick='//\\u2028\",\n\t\"<a onclick=\\\"/*\",\n\t\"<a onclick=\\\"/*/\",\n\t\"<a onclick=\\\"/**/\",\n\t\"<a onkeypress=\\\"&quot;\",\n\t\"<a onclick='&quot;foo&quot;\",\n\t\"<a onclick=&#39;foo&#39;\",\n\t\"<a onclick=&#39;foo\",\n\t\"<a onclick=\\\"&quot;foo'\",\n\t\"<a onclick=\\\"'foo&quot;\",\n\t\"<a onclick=\\\"`foo\",\n\t\"<A ONCLICK=\\\"'\",\n\t\"<a onclick=\\\"/\",\n\t\"<a onclick=\\\"'foo'\",\n\t\"<a onclick=\\\"'foo\\\\'\",\n\t\"<a onclick=\\\"'foo\\\\'\",\n\t\"<a onclick=\\\"/foo/\",\n\t\"<script>/foo/ /=\",\n\t\"<a onclick=\\\"1 /foo\",\n\t\"<a onclick=\\\"1 /*c*/ /foo\",\n\t\"<a onclick=\\\"/foo[/]\",\n\t\"<a onclick=\\\"/foo\\\\/\",\n\t\"<a onclick=\\\"/foo/\",\n\t\"<input checked style=\\\"\",\n\t\"<a style=\\\"//\",\n\t\"<a style=\\\"//</script>\",\n\t\"<a style='//\\n\",\n\t\"<a style='//\\r\",\n\t\"<a style=\\\"/*\",\n\t\"<a style=\\\"/*/\",\n\t\"<a style=\\\"/**/\",\n\t\"<a style=\\\"background: '\",\n\t\"<a style=\\\"background: &quot;\",\n\t\"<a style=\\\"background: '/foo?img=\",\n\t\"<a style=\\\"background: '/\",\n\t\"<a style=\\\"background: url(&#x22;/\",\n\t\"<a style=\\\"background: url('/\",\n\t\"<a style=\\\"background: url('/)\",\n\t\"<a style=\\\"background: url('/ \",\n\t\"<a style=\\\"background: url(/\",\n\t\"<a style=\\\"background: url( \",\n\t\"<a style=\\\"background: url( /image?name=\",\n\t\"<a style=\\\"background: url(x)\",\n\t\"<a style=\\\"background: url('x'\",\n\t\"<a style=\\\"background: url( x \",\n\t\"<!-- foo\",\n\t\"<!-->\",\n\t\"<!--->\",\n\t\"<!-- foo -->\",\n\t\"<script\",\n\t\"<script \",\n\t\"<script src=\\\"foo.js\\\" \",\n\t\"<script src='foo.js' \",\n\t\"<script type=text/javascript \",\n\t\"<script>\",\n\t\"<script>foo\",\n\t\"<script>foo</script>\",\n\t\"<script>foo</script><!--\",\n\t\"<script>document.write(\\\"<p>foo</p>\\\");\",\n\t\"<script>document.write(\\\"<p>foo<\\\\/script>\\\");\",\n\t\"<script>document.write(\\\"<script>alert(1)</script>\\\");\",\n\t\"<script>document.write(\\\"<script>\",\n\t\"<script>document.write(\\\"<script>alert(1)</script>\",\n\t\"<script>document.write(\\\"<script>alert(1)<!--\",\n\t\"<script>document.write(\\\"<script>alert(1)</Script>\\\");\",\n\t\"<script>document.write(\\\"<!--\\\");\",\n\t\"<script>let a = /</script\",\n\t\"<script>let a = /</script/\",\n\t\"<script type=\\\"text/template\\\">\",\n\t\"<script type=\\\"TEXT/JAVASCRIPT\\\">\",\n\t\"<script TYPE=\\\"text/template\\\">\",\n\t\"<script type=\\\"notjs\\\">\",\n\t\"<Script>\",\n\t\"<SCRIPT>foo\",\n\t\"<textarea>value\",\n\t\"<textarea>value</TEXTAREA>\",\n\t\"<textarea name=html><b\",\n\t\"<title>value\",\n\t\"<style>value\",\n\t\"<a xlink:href\",\n\t\"<a xmlns\",\n\t\"<a xmlns:foo\",\n\t\"<a xmlnsxyz\",\n\t\"<a data-url\",\n\t\"<a data-iconUri\",\n\t\"<a data-urlItem\",\n\t\"<a g:\",\n\t\"<a g:url\",\n\t\"<a g:iconUri\",\n\t\"<a g:urlItem\",\n\t\"<a g:value\",\n\t\"<a svg:style='\",\n\t\"<svg:font-face\",\n\t\"<svg:a svg:onclick=\\\"\",\n\t\"<svg:a svg:onclick=\\\"x()\\\">\",\n\t\"<script>var a = `\",\n\t\"<script>var a = `${\",\n\t\"<script>var a = `${}\",\n\t\"<script>var a = `${`\",\n\t\"<script>var a = `${var a = \\\"\",\n\t\"<script>var a = `${var a = \\\"`\",\n\t\"<script>var a = `${var a = \\\"}\",\n\t\"<script>var a = `${``\",\n\t\"<script>var a = `${`}\",\n\t\"<script>`${ {} } asd`</script><script>`${ {} }\",\n\t\"<script>var foo = `${ (_ => { return \\\"x\\\" })() + \\\"${\",\n\t\"<script>var a = `${ {</script><script>var b = `${ x }\",\n\t\"<script>var foo = `x` + \\\"${\",\n\t\"<script>function f() { var a = `${}`; }\",\n\t\"<script>{`${}`}\",\n\t\"<script>`${ function f() { return `${1}` }() }`\",\n\t\"<script>function f() {`${ function f() { `${1}` } }`}\",\n\t\"<script>`${ { `` }\",\n\t\"<script>`${ { }`\",\n\t\"<script>var foo = `${ foo({ a: { c: `${\",\n\t\"<script>var foo = `${ foo({ a: { c: `${ {{.}} }` }, b: \",\n\t\"<script>`${ `}\",\n"
