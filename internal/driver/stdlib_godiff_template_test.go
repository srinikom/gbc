package driver_test

import (
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"text/template"
)

// TestStdDifferentialTemplate: GBC's text/template (M42 T8, 0038 A6)
// against Go's, under -leakcheck: field access (embedded, through
// boxes, map keys, interface fields), methods with value and pointer
// receivers and (T, error) results, range over slices, sorted maps,
// integers and nil with $i/$v and else, break and continue, if/else
// if/with/else with, variables and assignment, every builtin but call
// (printf with widths, precision, MISSING and EXTRA), pipelines,
// define/template/block and redefinition, trim markers and comments,
// constants, nil, map and slice data, missingkey=error/zero, Delims,
// ExecuteTemplate, HTMLEscapeString/JSEscapeString, printing of
// composites, Go's parse and execution error texts, and (M81 T2)
// ParseFiles, ParseGlob and ParseFS (functions and methods, over a
// temporary directory and an fstest.MapFS: redefinition, the first
// file's name, error texts), Clone then Parse on the copy, and
// DefinedTemplates.
func TestStdDifferentialTemplate(t *testing.T) {
	goDiffRun(t, templateProg)
}

const templateProg = `package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing/fstest"
	"text/template"
)

type Celsius float64

func (c Celsius) String() string { return fmt.Sprintf("%.1f°C", float64(c)) }

type Item struct {
	Name  string
	Price int
	Tags  []string
}

func (i Item) Label() string { return strings.ToUpper(i.Name) }

func (i Item) Check() (bool, error) {
	if i.Price < 0 {
		return false, errors.New("negative price")
	}
	return i.Price > 10, nil
}

type Inner struct {
	Note string
}

type Order struct {
	Inner
	ID      int
	Items   []Item
	Meta    map[string]string
	Counts  map[int]int
	Temp    Celsius
	Owner   *Item
	None    *Item
	Paid    bool
	Rate    float64
	Any     any
	private int
}

func (o *Order) Total() int {
	t := 0
	for _, it := range o.Items {
		t += it.Price
	}
	return t
}

func run(name, text string, data any) {
	t, err := template.New(name).Parse(text)
	if err != nil {
		fmt.Println("parse error:", err)
		return
	}
	err = t.Execute(os.Stdout, data)
	if err != nil {
		fmt.Println()
		fmt.Println("exec error:", err)
	}
	fmt.Println("--")
}

func main() {
	o := Order{
		Inner:  Inner{Note: "fragile"},
		ID:     42,
		Items:  []Item{{"apple", 3, []string{"fruit", "red"}}, {"melon", 12, nil}, {"kiwi", -1, []string{"green"}}},
		Meta:   map[string]string{"zeta": "z", "alpha": "a", "mid": "m"},
		Counts: map[int]int{3: 30, 1: 10, 2: 20},
		Temp:   21.5,
		Owner:  &Item{"bob", 1, nil},
		Paid:   true,
		Rate:   0.25,
		Any:    "dyn",
	}
	run("fields", "{{.ID}} {{.Note}} {{.Inner.Note}} {{.Temp}} {{.Owner.Name}} {{.Paid}} {{.Rate}} {{.Any}} {{.Meta.alpha}} [{{.Meta.missing}}]\n", &o)
	run("methods", "{{.Total}} {{range .Items}}{{.Label}}:{{.Check}} {{end}}\n", &o)
	run("methoderr", "{{range .Items}}{{.Check}} {{end}}\n", &o)
	run("range", "{{range $i, $it := .Items}}{{$i}}={{$it.Name}}({{len $it.Tags}}) {{else}}none{{end}}\n{{range .Meta}}{{.}},{{end}}\n{{range $k, $v := .Counts}}{{$k}}:{{$v}} {{end}}\n{{range 3}}{{.}}{{end}}\n{{range .None}}x{{else}}empty{{end}}\n", &o)
	run("break", "{{range .Items}}{{if eq .Name \"melon\"}}{{continue}}{{end}}{{if lt .Price 0}}{{break}}{{end}}{{.Name}} {{end}}\n", &o)
	run("ifelse", "{{if .None}}a{{else if .Owner}}b{{else}}c{{end}} {{with .Owner}}{{.Name}}{{end}} {{with .None}}x{{else with .Meta}}{{.mid}}{{end}} {{if and .Paid (gt .ID 40)}}big{{end}} {{if or .None .Paid}}or{{end}} {{if not .Paid}}unpaid{{else}}paid{{end}}\n", &o)
	run("vars", "{{$x := .ID}}{{$x}} {{$x = 7}}{{$x}} {{$o := .}}{{range .Items}}{{$o.ID}}-{{.Name}} {{end}}{{$}}\n", 5)
	run("builtins", ` + "`" + `{{printf "%05d|%-6s|%.2f|%q|%v|%x" .ID .Note .Rate .Note .Paid 255}} {{print 1 2 "a" "b" 3}} {{println "x" 4}}{{len .Items}} {{index .Items 1}} {{index .Meta "mid"}} {{index .Counts 2}} {{slice "abcdef" 1 4}} {{html "<a href='x'>&</a>"}} {{js "it's \"q\" <b>"}} {{urlquery "a b&c=d/é"}}` + "`" + `+"\n", &o)
	run("compare", "{{eq 1 1}} {{eq 1 2 3 1}} {{ne \"a\" \"b\"}} {{lt 1 2}} {{le 2 2}} {{gt 3.5 1.5}} {{ge \"b\" \"a\"}} {{eq .ID 42}} {{lt .Rate 1.0}}\n", &o)
	run("pipes", "{{.Note | printf \"%s!\"}} {{\"x\" | printf \"%s-%s\" \"y\"}} {{.Items | len}} {{(index .Items 0).Name}} {{3 | printf \"%d\"}}\n", &o)
	run("define", ` + "`" + `{{define "row"}}<{{.Name}}:{{.Price}}>{{end}}{{range .Items}}{{template "row" .}}{{end}} {{block "foot" .ID}}id={{.}}{{end}}` + "`" + `+"\n", &o)
	run("trim", "a  {{- .ID -}}  b {{/* comment */}} c\n  {{- \"d\" }}\n", &o)
	run("constants", "{{1.5}} {{0x10}} {{'a'}} {{1e3}} {{-7}} {{true}} {{\"s\"}} {{` + "`" + `raw` + "`" + `}} {{nil | print}}\n", nil)
	run("nodata", "{{.}} {{.Foo}}\n", nil)
	run("mapdata", "{{.b}} {{.a}} {{range $k, $v := .}}{{$k}}{{$v}}{{end}}\n", map[string]int{"b": 2, "a": 1})
	run("slicedata", "{{index . 2}} {{len .}} {{range .}}{{.}};{{end}}\n", []string{"p", "q", "r"})
	// errors
	run("e1", "{{.Missing}}\n", &o)
	run("e2", "{{.None.Name}}\n", &o)
	run("e3", "{{index .Items 9}}\n", &o)
	run("e4", "{{template \"nope\"}}\n", &o)
	run("e5", "{{.ID 3}}\n", &o)
	run("e6", "{{.private}}\n", &o)
	run("e7", "{{len 3}}\n", &o)
	run("e8", "{{lt 1 \"a\"}}\n", &o)
	run("e9", "{{.Items.Name}}\n", &o)
	run("e10", "{{nil}}\n", &o)
	run("e11", "{{if}}\n", &o)
	run("e12", "{{.ID\n", &o)
	run("e13", "{{range .Items}}x\n", &o)
	run("e14", "{{end}}\n", &o)
	run("e15", "{{$y}}\n", &o)
	run("e16", "{{foo 1}}\n", &o)
	run("e17", "{{break}}\n", &o)
	run("e18", "{{printf}}\n", &o)
	run("e19", "{{3 | 4}}\n", &o)
	run("e20", "{{.Label 1}}\n", o.Items[0])
	run("e21", "{{printf \"%d %d\" 1}} {{printf \"%d\" 1 2}}\n", nil)
	// options and other entry points
	t := template.Must(template.New("opt").Option("missingkey=error").Parse("{{.x}}\n"))
	if err := t.Execute(os.Stdout, map[string]int{"y": 1}); err != nil {
		fmt.Println("exec error:", err)
	}
	t2 := template.Must(template.New("zero").Option("missingkey=zero").Parse("[{{.x}}]\n"))
	t2.Execute(os.Stdout, map[string]int{"y": 1})
	t3 := template.Must(template.New("delims").Delims("<<", ">>").Parse("<<.>> {{.}}\n"))
	t3.Execute(os.Stdout, "v")
	t4 := template.Must(template.New("main").Parse(` + "`" + `{{define "a"}}A{{.}}{{end}}{{define "b"}}B{{template "a" .}}{{end}}main` + "`" + `))
	t4.ExecuteTemplate(os.Stdout, "b", 1)
	fmt.Println()
	if err := t4.ExecuteTemplate(os.Stdout, "zz", 1); err != nil {
		fmt.Println("error:", err)
	}
	t4 = template.Must(t4.Parse(` + "`" + `{{define "a"}}a2{{end}}` + "`" + `))
	t4.ExecuteTemplate(os.Stdout, "b", 1)
	fmt.Println()
	t5 := template.New("empty")
	if err := t5.Execute(os.Stdout, 1); err != nil {
		fmt.Println("error:", err)
	}
	t6 := template.Must(template.New("print").Parse("{{.Items}}|{{.Meta}}|{{.Owner}}|{{.Temp}}\n"))
	t6.Execute(os.Stdout, o)
	t6.Execute(os.Stdout, &o)
	t7 := template.Must(template.New("dot").Parse("{{.}}\n"))
	t7.Execute(os.Stdout, []int{1, 2})
	t7.Execute(os.Stdout, map[string]bool{"z": true, "a": false})
	t7.Execute(os.Stdout, 3.5)
	t7.Execute(os.Stdout, nil)
	t7.Execute(os.Stdout, o.Items[1])
	fmt.Println(template.HTMLEscapeString("<x & 'y'>"), template.JSEscapeString("a'b\n"))
	files()
}

// ok prints a parse error; true: none.
func ok(label string, err error) bool {
	if err != nil {
		fmt.Println(label, "error:", err)
		return false
	}
	return true
}

// show executes the template name of t's set with 7.
func show(label string, t *template.Template, name string) {
	fmt.Print(label, " ", t.Name(), ": ")
	if err := t.ExecuteTemplate(os.Stdout, name, 7); err != nil {
		fmt.Print("exec error: ", err)
	}
	fmt.Println()
}

// files: ParseFiles, ParseGlob, ParseFS (functions and methods), Clone
// and DefinedTemplates (M81 T2). The test runs in a temporary
// directory; DefinedTemplates is printed for at most one template (Go
// lists them in map order).
func files() {
	os.MkdirAll("tmpl/sub", 0o755)
	os.WriteFile("tmpl/a.tmpl", []byte("A{{.}}{{template \"b.tmpl\" .}}{{define \"x\"}}X{{end}}"), 0o644)
	os.WriteFile("tmpl/b.tmpl", []byte("B{{template \"x\"}}"), 0o644)
	os.WriteFile("tmpl/sub/b.tmpl", []byte("SUB-B"), 0o644)
	os.WriteFile("tmpl/bad.txt", []byte("{{.X"), 0o644)
	os.WriteFile("tmpl/empty.tmpl", []byte("{{define \"x\"}}  {{end}}"), 0o644)
	os.WriteFile("tmpl/dup.tmpl", []byte("{{define \"x\"}}Y{{end}}"), 0o644)

	if t, err := template.ParseFiles("tmpl/a.tmpl", "tmpl/b.tmpl"); ok("files", err) {
		show("files", t, "a.tmpl")
		show("files", t, "b.tmpl")
		show("files", t, "nope")
	}
	if t, err := template.ParseFiles("tmpl/a.tmpl", "tmpl/b.tmpl", "tmpl/sub/b.tmpl"); ok("last-wins", err) {
		show("last-wins", t, "a.tmpl")
	}
	if t, err := template.ParseFiles("tmpl/a.tmpl", "tmpl/b.tmpl", "tmpl/empty.tmpl"); ok("empty-redef", err) {
		show("empty-redef", t, "a.tmpl")
		show("empty-redef", t, "empty.tmpl")
	}
	if t, err := template.ParseFiles("tmpl/a.tmpl", "tmpl/dup.tmpl", "tmpl/b.tmpl"); ok("redef", err) {
		show("redef", t, "a.tmpl")
	}
	if _, err := template.ParseFiles(); ok("none", err) {
		fmt.Println("none: no error")
	}
	if _, err := template.ParseFiles("tmpl/missing.tmpl"); ok("missing", err) {
		fmt.Println("missing: no error")
	}
	if _, err := template.ParseFiles("tmpl/a.tmpl", "tmpl/bad.txt"); ok("bad", err) {
		fmt.Println("bad: no error")
	}
	if t, err := template.ParseGlob("tmpl/*.tmpl"); ok("glob", err) {
		show("glob", t, "a.tmpl")
		show("glob", t, "dup.tmpl")
	}
	if _, err := template.ParseGlob("tmpl/*.nope"); ok("glob-none", err) {
		fmt.Println("glob-none: no error")
	}
	if _, err := template.ParseGlob("tmpl/x` + "`" + `y*"); ok("glob-quote", err) {
		fmt.Println("glob-quote: no error")
	}
	if _, err := template.ParseGlob("tmpl/["); ok("glob-bad", err) {
		fmt.Println("glob-bad: no error")
	}
	base := template.Must(template.New("a.tmpl").Parse("base{{.}}"))
	if t, err := base.ParseFiles("tmpl/b.tmpl"); ok("method-files", err) {
		show("method-files", t, "a.tmpl")
		show("method-files", t, "b.tmpl")
	}
	root := template.Must(template.New("root").Parse("R{{template \"x\"}}"))
	if t, err := root.ParseGlob("tmpl/a.tmpl"); ok("method-glob", err) {
		show("method-glob", t, "root")
	}
	fsys := fstest.MapFS{
		"web/page.html":   {Data: []byte("P{{template \"layout.html\" .}}")},
		"web/layout.html": {Data: []byte("L{{.}}")},
		"web/x/y.html":    {Data: []byte("Y")},
		"web/bad.html":    {Data: []byte("{{end}}")},
	}
	if t, err := template.ParseFS(fsys, "web/*.html"); ok("fs", err) {
		show("fs", t, "page.html")
	}
	if t, err := template.ParseFS(fsys, "web/[lp]*.html"); ok("fs-class", err) {
		show("fs-class", t, "page.html")
	}
	if t, err := template.ParseFS(fsys, "web/page.html", "web/*/*.html", "web/layout.html"); ok("fs2", err) {
		show("fs2", t, "page.html")
		show("fs2", t, "y.html")
	}
	if _, err := template.ParseFS(fsys, "web/page.html", "web/*.nope"); ok("fs-none", err) {
		fmt.Println("fs-none: no error")
	}
	if _, err := template.ParseFS(fsys, "web/["); ok("fs-bad", err) {
		fmt.Println("fs-bad: no error")
	}
	if _, err := template.ParseFS(fsys); ok("fs-nopattern", err) {
		fmt.Println("fs-nopattern: no error")
	}
	own := template.Must(template.New("layout.html").Parse("own"))
	if t, err := own.ParseFS(fsys, "web/page.html"); ok("fs-method", err) {
		show("fs-method", t, "page.html")
	}
	orig := template.Must(template.New("o").Parse("{{define \"v\"}}v1{{end}}O{{template \"v\"}}"))
	c, err := orig.Clone()
	if ok("clone", err) {
		c = template.Must(c.Parse("{{define \"v\"}}v2{{end}}"))
		c = template.Must(c.Parse("{{define \"w\"}}w{{end}}"))
		show("orig", orig, "o")
		show("clone", c, "o")
		show("clone", c, "w")
		show("orig", orig, "w")
	}
	fmt.Println(len(orig.DefinedTemplates()))
	fmt.Printf("%q\n", template.New("e").DefinedTemplates())
	one := template.Must(template.New("one").Parse("1"))
	fmt.Printf("%q\n", one.DefinedTemplates())
}
`

// templateFuzzProg answers one template per line (hex, h-prefixed):
// its parse error, or its output and execution error over a fixed
// datum, ended by a line "\x01." (the output goes to os.Stdout: GBC
// does not take a strings.Builder as an io.Writer, docs/limitations.md).
const templateFuzzProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"text/template"
)

type D struct {
	N int
	S string
	L []int
	M map[string]int
	P Q
	F float64
	B bool
}

func (d *D) Twice() int { return d.N * 2 }

// Q: a nested struct (a nested pointer prints as an address in Go,
// docs/limitations.md)
type Q struct {
	N int
	S string
}

func (q Q) Up() string { return q.S + "!" }

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for sc.Scan() {
		text, err := hex.DecodeString(sc.Text()[1:])
		if err != nil {
			fmt.Println(err)
			fmt.Println("\x01.")
			continue
		}
		d := D{N: 3, S: "s<&>", L: []int{1, 2, 3}, M: map[string]int{"b": 2, "a": 1}, P: Q{N: 9, S: "in"}, F: 1.5, B: true}
		t, err := template.New("f").Parse(string(text))
		if err != nil {
			fmt.Println("parse:", err)
			fmt.Println("\x01.")
			continue
		}
		err = t.Execute(os.Stdout, &d)
		fmt.Println()
		if err != nil {
			fmt.Println("exec:", err)
		}
		fmt.Println("\x01.")
	}
}
`

type D struct {
	N int
	S string
	L []int
	M map[string]int
	P Q
	F float64
	B bool
}

func (d *D) Twice() int { return d.N * 2 }

// Q: a nested struct (a nested pointer prints as an address in Go,
// docs/limitations.md)
type Q struct {
	N int
	S string
}

func (q Q) Up() string { return q.S + "!" }

func goTemplateAnswer(text string) string {
	var b strings.Builder
	d := D{N: 3, S: "s<&>", L: []int{1, 2, 3}, M: map[string]int{"b": 2, "a": 1}, P: Q{N: 9, S: "in"}, F: 1.5, B: true}
	t, err := template.New("f").Parse(text)
	if err != nil {
		fmt.Fprintln(&b, "parse:", err)
		return b.String()
	}
	err = t.Execute(&b, &d)
	fmt.Fprintln(&b)
	if err != nil {
		fmt.Fprintln(&b, "exec:", err)
	}
	// GBC's fmt formats an operand that does not fit %s anyway
	// (docs/limitations.md): eq's non-comparable errors print %s of
	// a composite
	return badS.ReplaceAllString(strings.ReplaceAll(b.String(), "driver_test.", "main."), "$1")
}

// complexLike matches what may lex as a complex constant.
var complexLike = regexp.MustCompile(`[0-9._+\-]i|0[xX][0-9a-fA-F_.pP+\-]*i`)

var badS = regexp.MustCompile(`%!s\([^=()]*=([^()]*)\)`)

// templateUnsupported reports template text using what GBC does not
// provide (docs/limitations.md): the call builtin, complex constants,
// explicit printf argument indexes, slice of non-strings, and fmt verbs
// other than %v and %T (fmt formats an operand that does not fit its
// verb anyway; TestStdDifferentialTemplate covers fitting verbs).
func templateUnsupported(text string) bool {
	if strings.Contains(text, "\x01") || strings.Contains(text, "call") || strings.Contains(text, "slice") || strings.Contains(text, "[") ||
		complexLike.MatchString(text) {
		return true
	}
	for i := strings.IndexByte(text, '%'); i >= 0; i = strings.IndexByte(text, '%') {
		text = strings.TrimLeft(text[i+1:], "+-# 0123456789.*")
		if text != "" && !strings.ContainsRune("vT%", rune(text[0])) {
			return true
		}
		if text != "" {
			text = text[1:]
		}
	}
	return false
}

// FuzzTemplate: arbitrary template text parsed and executed by GBC's
// text/template over a fixed datum equals Go's: parse errors, output
// and execution errors (M42 T8). Run with go test ./internal/driver
// -run '^$' -fuzz FuzzTemplate.
func FuzzTemplate(f *testing.F) {
	for _, s := range []string{"{{.N}} {{.S}} {{.P.S}} {{.Twice}}", "{{range $i, $v := .L}}{{$i}}{{$v}}{{end}}",
		"{{range .M}}{{.}}{{else}}e{{end}}", "{{if .B}}y{{else if .N}}n{{end}}", "{{with .P}}{{.N}}{{end}}",
		`{{define "a"}}A{{.}}{{end}}{{template "a" .N}}`, `{{printf "%5.2f|%q" .F .S}} {{html .S}} {{len .L}}`,
		`{{index .M "a"}} {{eq .N 3}} {{lt 1 2}} {{and .B .N}} {{or 0 .S}} {{not .B}}`, "{{.Nope}}", "{{.P.Up}} {{.P.X}}",
		"{{- .N -}} x {{/* c */}}", "{{$x := 1}}{{$x = 2}}{{$x}}", "{{range 4}}{{if eq . 2}}{{break}}{{end}}{{.}}{{end}}",
		"{{", "{{end}}", `{{.N | printf "%d"}}`, `{{"a\x41" | js}} {{'x'}} {{0x1F}} {{1e2}}`, "{{print nil}}", "{{eq $ $}} {{eq .P .P}} {{eq .L .L}}", ""} {
		f.Add(s)
	}
	// built before fuzzing: the fuzzer treats an input taking more
	// than 10 s (the build) as a hang
	c := startCoproc(f, "template", templateFuzzProg)
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 400 || templateUnsupported(text) {
			t.Skip() // keeps executions fast; documented gaps
		}
		got := c.askUntil(t, "h"+hex.EncodeToString([]byte(text)), "\x01.\n")
		if want := goTemplateAnswer(text); got != want {
			t.Errorf("template %q:\ngbc:\n%s\ngo:\n%s", text, got, want)
		}
	})
}
