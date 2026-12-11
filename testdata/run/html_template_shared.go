// gocompat

// html/template (M81 T4, docs/design/0080-html-template-expvar-suffixarray.md
// decisions 5 (B) and 6): a package-level template set executed from
// several goroutines (escaped once under the set's write lock, executed
// under read locks), ExecuteTemplate of a page and a template called in
// two contexts (a derived template), and the auto-escaping examples of
// Go's package documentation: #ZgotmplZ for an unsafe URL, attribute,
// JS and CSS contexts, template.HTML passed through.
package main

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"sync"
)

var pages = template.Must(template.New("layout").Parse(
	`{{define "title"}}{{.Title}}{{end}}` +
		`{{define "page"}}<h1>{{template "title" .}}</h1><a href="{{.URL}}" title="{{template "title" .}}">{{.Name}}</a>{{end}}` +
		`<html>{{template "page" .}}</html>`))

type Item struct {
	Title string
	URL   string
	Name  string
}

func main() {
	type result struct {
		i int
		s string
	}
	var wg sync.WaitGroup
	results := make(chan result, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var b bytes.Buffer
			it := Item{Title: fmt.Sprintf("<item %d>", i), URL: fmt.Sprintf("/x?q=%d&r=<%d>", i, i), Name: "O'Reilly & co"}
			if i%2 == 0 {
				if err := pages.Execute(&b, &it); err != nil {
					fmt.Println(err)
				}
			} else {
				if err := pages.ExecuteTemplate(&b, "page", &it); err != nil {
					fmt.Println(err)
				}
			}
			results <- result{i, b.String()}
		}(i)
	}
	wg.Wait()
	close(results)
	out := make([]string, 4)
	for r := range results {
		out[r.i] = r.s
	}
	for _, s := range out {
		fmt.Println(s)
	}

	// Go's documentation: "Hello, <script>..." is escaped in text,
	// an unsafe URL becomes #ZgotmplZ, a JS value is a JS literal.
	t := template.Must(template.New("doc").Parse(`Hello, {{.}}!` + "\n"))
	t.Execute(os.Stdout, "<script>alert('you have been pwned')</script>")
	u := template.Must(template.New("url").Parse(`<a href="{{.}}">link</a>` + "\n"))
	u.Execute(os.Stdout, "javascript:alert(1)")
	u.Execute(os.Stdout, "https://example.com/?q=a b")
	ctx := template.Must(template.New("ctx").Parse(
		`<a title='{{.}}' href='/search?q={{.}}' onx='f({{.}})' style='color: {{.}}'>{{.}}</a>` + "\n"))
	ctx.Execute(os.Stdout, `O'Reilly: How are <i>you</i>?`)
	safe := template.Must(template.New("safe").Parse(`<p>{{.}}</p>` + "\n"))
	safe.Execute(os.Stdout, template.HTML(`<b>World</b>`))
	fmt.Println(pages.DefinedTemplates() != "")
}
