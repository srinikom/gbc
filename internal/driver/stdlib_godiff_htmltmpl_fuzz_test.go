package driver_test

import (
	"encoding/hex"
	"fmt"
	htmltemplate "html/template"
	"strings"
	"testing"
)

// FuzzHTMLTemplate: arbitrary template text parsed, escaped and executed
// by GBC's html/template over a fixed datum equals Go's: parse errors,
// escaping errors, output and execution errors (M81 T4,
// docs/design/0080-html-template-expvar-suffixarray.md decisions 5-7).
// Run with go test ./internal/driver -run '^$' -fuzz FuzzHTMLTemplate.
func FuzzHTMLTemplate(f *testing.F) {
	for _, s := range []string{"{{.S}} {{.N}}", `<a href="{{.U}}" title='{{.S}}'>{{.S}}</a>`,
		"<script>var x = {{.}}; var s = '{{.S}}';</script>", `<p style="color: {{.S}}">{{range .L}}<i>{{.}}</i>{{end}}</p>`,
		`{{define "a"}}{{.}}{{end}}<b>{{template "a" .S}}</b><a href="/x?q={{template "a" .S}}">`,
		`<a href="{{if .B}}/a?b={{else}}/c#{{end}}{{.S}}">`, "<textarea>{{.S}}</textarea><!-- {{.S}} -->",
		`<a onclick="f({{.L}})">{{.S | html}}</a>`, "<a {{.S}}>", "{{.S | urlquery}}", "<img srcset={{.U}}>",
		`{{range .L}}{{if eq . 2}}{{break}}{{end}}<a href="{{.}}">{{end}}`, "<script>`{{.S}}`</script>", "{{", "<a href='{{.S}}", ""} {
		f.Add(s)
	}
	// built before fuzzing: the fuzzer treats an input taking more
	// than 10 s (the build) as a hang
	c := startCoproc(f, "htmltemplate", htmlTmplFuzzProg)
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 400 || templateUnsupported(text) {
			t.Skip() // keeps executions fast; documented gaps
		}
		got := c.askUntil(t, "h"+hex.EncodeToString([]byte(text)), "\x01.\n")
		if want := goHTMLTemplateAnswer(text); got != want {
			t.Errorf("template %q:\ngbc:\n%s\ngo:\n%s", text, got, want)
		}
	})
}

const htmlTmplFuzzProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"html/template"
	"os"
)

type H struct {
	N int
	S string
	U string
	L []int
	B bool
}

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
		d := H{N: 3, S: "O'Re<i>lly & \"co\"", U: "javascript:alert(1)", L: []int{1, 2, 3}, B: true}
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

type htmlFuzzData struct {
	N int
	S string
	U string
	L []int
	B bool
}

func goHTMLTemplateAnswer(text string) string {
	var b strings.Builder
	d := htmlFuzzData{N: 3, S: "O'Re<i>lly & \"co\"", U: "javascript:alert(1)", L: []int{1, 2, 3}, B: true}
	t, err := htmltemplate.New("f").Parse(text)
	if err != nil {
		fmt.Fprintln(&b, "parse:", err)
		return b.String()
	}
	err = t.Execute(&b, &d)
	fmt.Fprintln(&b)
	if err != nil {
		fmt.Fprintln(&b, "exec:", err)
	}
	return badS.ReplaceAllString(strings.ReplaceAll(strings.ReplaceAll(b.String(), "driver_test.htmlFuzzData", "main.H"), "driver_test.", "main."), "$1")
}
