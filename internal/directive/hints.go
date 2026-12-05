package directive

import (
	"bufio"
	"bytes"
	"fmt"
	"go/token"
	"strings"
)

// Hints files (docs/design/0040-go-source-mode.md decision 6, "Hints
// file format", M50 T5): gbc.hints in the main module gives directives
// for packages of other modules, which cannot be edited.

// HintsFile is the conventional name, next to go.mod.
const HintsFile = "gbc.hints"

// Section is the hints of one package at one module version.
type Section struct {
	Pkg, Version string
	Line         int
	Hints        []Hint
}

// Hint is one entry: a target in the package and a directive for it.
type Hint struct {
	Line   int
	Target Target
	// Dir has Name, Args and Kind set; Node and Pos are set when the
	// hint is applied to the package's syntax (T6).
	Dir Directive
}

// Target names a declaration: func F, func (T).M, func (*T).M, type T,
// field T.f, method I.M.
type Target struct {
	Kind   Kind
	Recv   string // the receiver type of a method (func), the struct (field) or interface (method)
	Ptr    bool   // func (*T).M
	Name   string // the function, method, type or field name
	source string
}

func (t Target) String() string { return t.source }

// HintsError is a problem at a line of a hints file.
type HintsError struct {
	File string
	Line int
	Msg  string
}

func (e HintsError) Error() string { return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg) }

// ParseHints reads a hints file. It checks what can be checked without
// the packages: syntax, versions, duplicate sections, and each
// directive against the catalog (name, placement, arguments that do not
// depend on the declaration), sharing the in-source directive parser.
func ParseHints(file string, src []byte) ([]Section, []HintsError) {
	var secs []Section
	var errs []HintsError
	bad := func(line int, format string, args ...any) {
		errs = append(errs, HintsError{file, line, fmt.Sprintf(format, args...)})
	}
	first := map[string]int{}
	sc := bufio.NewScanner(bytes.NewReader(src))
	cur, header := -1, false
	for n := 1; sc.Scan(); n++ {
		raw := sc.Text()
		text := strings.TrimSpace(raw)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		if raw[0] != ' ' && raw[0] != '\t' {
			cur, header = -1, true
			pkg, ver, ok := strings.Cut(text, "@")
			switch {
			case !ok || pkg == "" || ver == "" || strings.ContainsAny(text, " \t"):
				bad(n, "%q: want IMPORT/PATH@VERSION", text)
				continue
			case !strings.HasPrefix(ver, "v"):
				bad(n, "%q: the version must start with v", text)
				continue
			}
			if l, dup := first[pkg]; dup {
				bad(n, "%s is listed twice (first at line %d)", pkg, l)
				continue
			}
			first[pkg] = n
			secs = append(secs, Section{Pkg: pkg, Version: ver, Line: n})
			cur = len(secs) - 1
			continue
		}
		i := strings.Index(text, Prefix)
		if i < 0 {
			bad(n, "want TARGET %sNAME [ARGS], got %q", Prefix, text)
			continue
		}
		tgt, msg := parseTarget(strings.TrimSpace(text[:i]))
		if msg != "" {
			bad(n, "%s", msg)
			continue
		}
		name, args, msg := parse(text[i:])
		if msg != "" {
			bad(n, "%s", msg)
			continue
		}
		d := Directive{Name: name, Args: args, Kind: tgt.Kind}
		if msg := checkHint(d); msg != "" {
			bad(n, "%s", msg)
			continue
		}
		if cur < 0 {
			if !header {
				bad(n, "an entry before any \"IMPORT/PATH@VERSION\" header")
			}
			continue // under a bad header, already reported
		}
		secs[cur].Hints = append(secs[cur].Hints, Hint{Line: n, Target: tgt, Dir: d})
	}
	return secs, errs
}

// parseTarget parses "func F", "func (T).M", "func (*T).M", "type T",
// "field T.f" and "method I.M".
func parseTarget(s string) (Target, string) {
	kw, rest, _ := strings.Cut(s, " ")
	rest = strings.TrimSpace(rest)
	t := Target{source: s}
	if rest == "" {
		if kw == "" {
			return t, "missing target"
		}
		return t, "missing name after " + kw
	}
	switch kw {
	case "func":
		t.Kind = Func
		if strings.HasPrefix(rest, "(") {
			end := strings.Index(rest, ").")
			if end < 0 {
				return t, fmt.Sprintf("bad receiver %q: want (T).M or (*T).M", rest)
			}
			r := rest[1:end]
			t.Ptr = strings.HasPrefix(r, "*")
			t.Recv, t.Name = strings.TrimPrefix(r, "*"), rest[end+2:]
			if !isIdent(t.Recv) || !isIdent(t.Name) {
				return t, fmt.Sprintf("bad receiver %q: want (T).M or (*T).M", rest)
			}
			return t, ""
		}
		t.Name = rest
	case "type":
		t.Kind, t.Name = TypeSpec, rest
	case "field", "method":
		t.Kind = Field
		if kw == "method" {
			t.Kind = Method
		}
		r, m, ok := strings.Cut(rest, ".")
		if !ok || !isIdent(r) || !isIdent(m) {
			if kw == "field" {
				return t, fmt.Sprintf("want field T.f, got %q", rest)
			}
			return t, fmt.Sprintf("want method I.M, got %q", rest)
		}
		t.Recv, t.Name = r, m
		return t, ""
	default:
		return t, fmt.Sprintf("unknown target %q: want func, type, field or method", kw)
	}
	if !isIdent(t.Name) {
		return t, fmt.Sprintf("bad name %q", t.Name)
	}
	return t, ""
}

func isIdent(s string) bool { return token.IsIdentifier(s) }

// checkHint checks a hint's directive against the catalog: the name,
// the placement (statements cannot be addressed), and the arguments
// whose form does not depend on the declaration. The rest of Validate
// runs when the hint is applied to the package (T6).
func checkHint(d Directive) string {
	sp, ok := catalog[d.Name]
	if !ok {
		msg := fmt.Sprintf("unknown directive %s%s", Prefix, d.Name)
		if s := suggest(d.Name); s != "" {
			msg += fmt.Sprintf(" (did you mean %s%s?)", Prefix, s)
		}
		return msg
	}
	var kinds []Kind // the placements a hint can address
	for _, k := range sp.kinds {
		if k != Stmt {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		return fmt.Sprintf("%s%s applies to a statement, which a hint cannot address", Prefix, d.Name)
	}
	if !hasKind(kinds, d.Kind) {
		var ks []string
		for _, k := range kinds {
			ks = append(ks, article(k.String()))
		}
		return fmt.Sprintf("%s%s applies to %s, not %s", Prefix, d.Name, strings.Join(ks, " or "), article(d.Kind.String()))
	}
	var msg string
	switch d.Name {
	case "shared":
		msg = sharedArgs(d)
	case "unsupported":
		msg = unsupportedArgs(d)
	case "mut", "weak", "borrows", "closer":
		msg = noArgs(d)
	case "recv":
		if len(d.Args) != 1 || d.Args[0] != "ref" && d.Args[0] != "mut" && d.Args[0] != "own" {
			msg = "ref, mut or own expected"
		}
	}
	if msg != "" {
		return fmt.Sprintf("%s%s: %s", Prefix, d.Name, msg)
	}
	return ""
}
