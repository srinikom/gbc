package translate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"regexp"
	"sort"
	"strings"
)

// Report writes gbc translate's default output (docs/design/0040-go-
// source-mode.md decision 7, M48 T19): every place a directive is
// needed, with the directive text; stale directives; errors no
// directive fixes; other warnings; and what GBC decides, the inferred
// GBC form of each function and type at its Go line. name turns a file
// path into the name to print.
func (r *Result) Report(w io.Writer, name func(string) string) {
	pos := func(p token.Position) string {
		if !p.IsValid() {
			return ""
		}
		return fmt.Sprintf("%s:%d", name(p.Filename), p.Line)
	}
	var needed, fails []string
	neededAt := map[string]int{} // a directive fixing several errors is listed once
	for _, d := range r.Errors {
		if d.Fix.Directive != "" {
			at := token.Position{Filename: d.Fix.File, Line: d.Fix.Line}
			why := strings.TrimPrefix(d.Msg, "cannot translate: ")
			where := pos(at)
			if d.Fix.Section != "" && d.Fix.Hint != "" {
				// a read-only dependency (M50 T7): the gbc.hints entry
				where = fmt.Sprintf("gbc.hints: %s: %s", d.Fix.Section, d.Fix.Hint)
			}
			key := where + ": " + d.Fix.Directive
			if i, ok := neededAt[key]; ok {
				needed[i] += fmt.Sprintf("\n\tfor %s:%d: %s", name(d.Pos.Filename), d.Pos.Line, why)
				continue
			}
			neededAt[key] = len(needed)
			needed = append(needed, fmt.Sprintf("%s\n\tfor %s:%d: %s", key, name(d.Pos.Filename), d.Pos.Line, why))
			continue
		}
		fails = append(fails, fmt.Sprintf("%s:%d:%d: %s", name(d.Pos.Filename), d.Pos.Line, d.Pos.Column, d.Msg))
	}
	var stale, warns []string
	for _, d := range r.Warnings {
		s := fmt.Sprintf("%s:%d:%d: %s", name(d.Pos.Filename), d.Pos.Line, d.Pos.Column, d.Msg)
		if strings.HasPrefix(d.Msg, "stale directive ") {
			stale = append(stale, s)
		} else {
			warns = append(warns, s)
		}
	}
	section := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(w, "%s (%d):\n", title, len(items))
		for _, s := range items {
			fmt.Fprintf(w, "  %s\n", s)
		}
		fmt.Fprintln(w)
	}
	section("directives needed", needed)
	section("stale directives", stale)
	section("cannot translate", fails)
	section("warnings", warns)
	if len(r.Lowered) > 0 {
		fmt.Fprintln(w, "GBC decisions:")
		for _, l := range r.Lowered {
			for _, d := range l.decisions() {
				fmt.Fprintf(w, "  %s:%d: %s\n", name(l.GoFile), d.line, d.text)
			}
		}
		fmt.Fprintln(w)
	}
	switch {
	case r.OK():
		fmt.Fprintln(w, "ok: translates with no directives needed")
	default:
		fmt.Fprintf(w, "%d directive(s) needed, %d other error(s)\n", len(needed), len(fails))
	}
}

type decision struct {
	line int
	text string
}

// decisions lists the GBC form of each top-level function and type of
// the lowered file, at the Go line it came from.
func (l *Lowered) decisions() []decision {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", l.Src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	goLine := func(p token.Pos) int {
		g, _ := l.GoOffset(int(p) - 1)
		return 1 + bytes.Count(l.goSrc[:min(g, len(l.goSrc))], []byte("\n"))
	}
	var out []decision
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			out = append(out, decision{goLine(d.Pos()), "func " + funcSig(d)})
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, s := range d.Specs {
				ts := s.(*ast.TypeSpec)
				var b bytes.Buffer
				printer.Fprint(&b, fset, ts)
				out = append(out, decision{goLine(ts.Pos()), "type " + oneLine(b.String())})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].line < out[j].line })
	return out
}

var spaceRe = regexp.MustCompile(`\s*\n\s*`)

// oneLine joins a printed declaration's lines with "; ".
func oneLine(s string) string {
	s = spaceRe.ReplaceAllString(strings.TrimSpace(s), "; ")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "{; ", "{ ")
	return strings.ReplaceAll(s, "; }", " }")
}
