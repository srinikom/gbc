package main

// html/template members GBC does not provide (M81 T4,
// docs/design/0080-html-template-expvar-suffixarray.md decisions 5 (B),
// 7 and 8): a set is one owned value, so the New method, Lookup and
// Templates (handles into the set) are not provided; Funcs needs calls of
// function values; AddParseTree and Tree need text/template/parse.

import (
	"html/template"
	"os"
	"strings"
)

func main() {
	t := template.Must(template.New("base").Parse(`{{define "x"}}x{{end}}`))
	t.Funcs(template.FuncMap{"up": strings.ToUpper}) // CANNOT "call of template.Funcs, which is //gbc:unsupported"
	p := t.New("page")                               // CANNOT "call of template.New, which is //gbc:unsupported: \"the New method of html/template.Template is not provided by GBC"
	_ = p
	if t.Lookup("x") == nil { // CANNOT "call of template.Lookup, which is //gbc:unsupported"
		return
	}
	_ = len(t.Templates())          // CANNOT "call of template.Templates, which is //gbc:unsupported"
	_, _ = t.AddParseTree("y", nil) // CANNOT "call of template.AddParseTree, which is //gbc:unsupported"
	_ = t.Tree                      // CANNOT "Tree"
	t.Execute(os.Stdout, nil)
}
