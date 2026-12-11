package driver_test

import (
	"strings"
	"testing"
)

// TestStdDifferentialHTMLTemplate: html/template (M81 T4,
// docs/design/0080-html-template-expvar-suffixarray.md decisions 5-7)
// against Go's: every input of Go's TestEscape (text, attributes, URLs,
// JS, CSS, RCDATA, comments, srcset, meta content; executed on a struct
// with json.Marshaler fields and on a pointer to it, then again) and of
// TestErrors (branches ending in different contexts, unfinished
// escapes, ambiguous URLs, predefined escapers, ErrorCode and the error
// texts, the same error on a second Execute); {{define}}, {{template}}
// (a template called in two contexts: derived templates) and {{block}};
// ExecuteTemplate of a defined, an undefined and an empty name; ParseFS
// over an fstest.MapFS, ParseFiles errors; Clone before and after
// Execute; "cannot Parse after Execute"; Delims; Option
// missingkey=error; the #ZgotmplZ and auto-escaping examples of Go's
// documentation; HTMLEscapeString, JSEscapeString, HTMLEscaper,
// JSEscaper, URLQueryEscaper, IsTrue. Output equal to Go's, under
// -leakcheck.
func TestStdDifferentialHTMLTemplate(t *testing.T) {
	goDiffRun(t, strings.NewReplacer("ESCAPE_INPUTS", htmlTmplEscapeInputs, "ERROR_INPUTS", htmlTmplErrorInputs).Replace(htmlTmplProg))
}

const htmlTmplProg = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"os"
	"testing/fstest"
)

type badMarshaler struct{}

func (x *badMarshaler) MarshalJSON() ([]byte, error) {
	// Keys in valid JSON must be double quoted as must all strings.
	return []byte("{ foo: 'not quite valid JSON' }"), nil
}

type goodMarshaler struct{}

func (x *goodMarshaler) MarshalJSON() ([]byte, error) {
	return []byte("{ \"<foo>\": \"O'Reilly\" }"), nil
}

type Data struct {
	F, T       bool
	C, G, H, I string
	A, E       []string
	B, M       *badMarshaler
	N          int
	U          any
	Z          *int
	W          template.HTML
}

type Page struct {
	Title string
	URL   string
	Items []string
	Attr  string
	JS    string
	Style string
	Safe  template.HTML
}

func run(name, in string, data any) {
	t, err := template.New(name).Parse(in)
	if err != nil {
		fmt.Printf("%s: parse error: %v\n", name, err)
		return
	}
	var b bytes.Buffer
	err = t.Execute(&b, data)
	fmt.Printf("%s: %q %v\n", name, b.String(), err)
	var b2 bytes.Buffer
	err2 := t.Execute(&b2, data)
	fmt.Printf("%s: again %q %v\n", name, b2.String(), err2)
	var e *template.Error
	if errors.As(err, &e) {
		fmt.Printf("%s: code %d name %q line %d\n", name, int(e.ErrorCode), e.Name, e.Line)
	}
}

func main() {
	data := Data{
		F: false,
		T: true,
		C: "<Cincinnati>",
		G: "<Goodbye>",
		H: "<Hello>",
		A: []string{"<a>", "<b>"},
		E: []string{},
		N: 42,
		W: template.HTML("&iexcl;<b class=\"foo\">Hello</b>, <textarea>O'World</textarea>!"),
		I: "${ asd ` + "``" + ` }",
	}
	for i, in := range escapeInputs {
		run(fmt.Sprintf("escape%d", i), in, &data)
	}
	for i, in := range errorInputs {
		run(fmt.Sprintf("errors%d", i), in, nil)
	}
	page := Page{
		Title: "<script>alert('x')</script>",
		URL:   "javascript:alert(1)",
		Items: []string{"a&b", "<i>", "\"q\""},
		Attr:  "x\" onmouseover=\"evil()",
		JS:    "</script><script>alert(2)",
		Style: "expression(alert(3))",
		Safe:  template.HTML("<b>safe</b>"),
	}
	// Go's documentation examples
	run("doc1", "<a href=\"{{.URL}}\">{{.Title}}</a>", &page)
	run("doc2", "<script>var pair = {{.}};</script>", map[string]string{"A": "foo", "B": "bar"})
	run("doc3", "<a title='{{.Attr}}' href='/search?q={{.Title}}'>{{range .Items}}<li>{{.}}{{end}}</a>", &page)
	run("doc4", "<p style=\"color: {{.Style}}\">{{.Safe}}</p><script>var s = \"{{.JS}}\";</script>", &page)
	run("doc5", "Hello, {{.}}!", "<script>alert('you have been pwned')</script>")
	run("doc6", "<a onclick='f({{.}})'>", "O'Reilly")
	run("doc7", "<img srcset=\"{{.}} 1x\">", "javascript:x")

	// define, template, block; a template called in two contexts
	set := template.Must(template.New("page").Parse(
		"{{define \"item\"}}{{.}}{{end}}" +
			"<p>{{template \"item\" .Title}}</p><a href=\"/x?q={{template \"item\" .Title}}\">" +
			"<script>var t = {{template \"item\" .Title}};</script>" +
			"{{block \"footer\" .}}<footer>{{.URL}}</footer>{{end}}"))
	var b bytes.Buffer
	fmt.Println(set.Execute(&b, &page), b.String())
	b.Reset()
	fmt.Println(set.ExecuteTemplate(&b, "item", "<x>"), b.String())
	b.Reset()
	fmt.Println(set.ExecuteTemplate(&b, "footer", &page), b.String())
	b.Reset()
	fmt.Println(set.ExecuteTemplate(&b, "nosuch", &page), b.String())
	_, err := set.Clone()
	fmt.Println("clone after execute:", err)
	_, err = set.Parse("more")
	fmt.Println("parse after execute:", err)

	empty := template.Must(template.New("root").Parse("{{define \"e\"}}{{end}}{{define \"f\"}}f{{end}}"))
	b.Reset()
	fmt.Println(empty.ExecuteTemplate(&b, "e", nil), b.String())
	fmt.Println(template.New("unparsed").Execute(&b, nil))
	fmt.Println(template.New("unparsed").ExecuteTemplate(&b, "unparsed", nil))

	// Clone before Execute, then a variant
	base := template.Must(template.New("base").Parse("<h1>{{template \"body\" .}}</h1>{{define \"body\"}}base {{.}}{{end}}"))
	variant, err := base.Clone()
	if err != nil {
		fmt.Println(err)
		return
	}
	variant = template.Must(variant.Parse("{{define \"body\"}}variant <{{.}}>{{end}}"))
	b.Reset()
	fmt.Println(base.Execute(&b, "<x>"), b.String())
	b.Reset()
	fmt.Println(variant.Execute(&b, "<y>"), b.String())

	// ParseFS and ParseFiles
	fsys := fstest.MapFS{
		"layout.html": {Data: []byte("<html>{{template \"content\" .}}</html>")},
		"content.html": {Data: []byte("{{define \"content\"}}<p title=\"{{.}}\">{{.}}</p>{{end}}")},
	}
	fsT, err := template.ParseFS(fsys, "layout.html", "content.html")
	if err != nil {
		fmt.Println(err)
	} else {
		b.Reset()
		fmt.Println(fsT.Name(), fsT.Execute(&b, "a\"b<c>"), b.String())
		b.Reset()
		fmt.Println(fsT.ExecuteTemplate(&b, "content.html", "z"), b.String())
	}
	_, err = template.ParseFS(fsys, "*.txt")
	fmt.Println(err)
	_, err = template.ParseFiles()
	fmt.Println(err)
	_, err = template.ParseFiles("/nonexistent/x.html")
	fmt.Println(err != nil)
	_, err = template.ParseGlob("/nonexistent/*.html")
	fmt.Println(err)
	dir, _ := os.MkdirTemp("", "htmltmpl")
	os.WriteFile(dir+"/a.tmpl", []byte("A{{.}}{{template \"b.tmpl\" .}}"), 0o644)
	os.WriteFile(dir+"/b.tmpl", []byte("<b>{{.}}</b>"), 0o644)
	globT, err := template.ParseGlob(dir + "/*.tmpl")
	if err != nil {
		fmt.Println(err)
	} else {
		b.Reset()
		fmt.Println(globT.Name(), globT.Execute(&b, "<&>"), b.String())
	}
	os.RemoveAll(dir)

	// Delims and Option
	d := template.Must(template.New("d").Delims("[[", "]]").Parse("<a href=\"[[.]]\">[[.]]</a>"))
	b.Reset()
	fmt.Println(d.Execute(&b, "javascript:x"), b.String())
	o := template.Must(template.New("o").Option("missingkey=error").Parse("{{.missing}}"))
	b.Reset()
	fmt.Println(o.Execute(&b, map[string]string{"x": "y"}), b.String())

	fmt.Println(template.HTMLEscapeString("<a href=\"x\">&'</a>"))
	fmt.Println(template.JSEscapeString("</script>'\"\\ "))
	fmt.Println(template.HTMLEscaper("<", 1, ">"))
	fmt.Println(template.JSEscaper("a'", 2))
	fmt.Println(template.URLQueryEscaper("a b&c", "/"))
	for _, v := range []any{0, 1, "", "x", nil, []int{}, []int{1}, false, true, 0.0, map[string]int{}} {
		tr, ok := template.IsTrue(v)
		fmt.Print(tr, ok, " ")
	}
	fmt.Println()
}

var escapeInputs = []string{
ESCAPE_INPUTS}

var errorInputs = []string{
ERROR_INPUTS}
`
