// Package diag holds compiler diagnostics with source positions.
//
// Diagnostics are rendered in a stable format so regression tests can assert
// on them:
//
//	file.go:12:5: error[move]: use of moved value: xs
//		file.go:10:7: note: value moved here
package diag

import (
	"fmt"
	"go/token"
	"regexp"
	"sort"
	"strings"
)

// Categories used by the compiler. Tests assert on these.
const (
	Syntax      = "syntax"
	Unsupported = "unsupported"
	Type        = "type"
	Move        = "move"
	Init        = "init"
	Borrow      = "borrow"
	Lifetime    = "lifetime"
	Mutability  = "mutability"
	Send        = "send" // transfer or sharing between goroutines (0010, 0011)
	Internal    = "internal"
	Translate   = "translate" // Go source that cannot be lowered to GBC (0040)
)

// Note is a secondary location attached to a diagnostic.
type Note struct {
	Pos token.Position
	Msg string
}

// Diagnostic is a single compile error.
type Diagnostic struct {
	Pos      token.Position
	Category string
	Msg      string
	Notes    []Note
	// Cause is the checker's category (move, borrow, ...) of an error
	// reported under another category: a Go-input error the GBC checker
	// found is shown as error[translate] (0040) with its cause kept here
	// for the fail fixtures (M53 T6). Not printed.
	Cause string
}

func (d Diagnostic) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: error[%s]: %s", fmtPos(d.Pos), d.Category, d.Msg)
	for _, n := range d.Notes {
		fmt.Fprintf(&b, "\n\t%s: note: %s", fmtPos(n.Pos), n.Msg)
	}
	return b.String()
}

func fmtPos(p token.Position) string {
	if !p.IsValid() {
		return "<unknown>"
	}
	return fmt.Sprintf("%s:%d:%d", p.Filename, p.Line, p.Column)
}

// List collects diagnostics for one compilation.
type List struct {
	Fset  *token.FileSet
	Items []Diagnostic
	seen  map[string]bool
}

func NewList(fset *token.FileSet) *List { return &List{Fset: fset, seen: map[string]bool{}} }

// Errorf records a diagnostic. Duplicate (position, message) pairs are dropped.
func (l *List) Errorf(pos token.Pos, cat, format string, args ...any) *Diagnostic {
	return l.Add(l.Fset.Position(pos), cat, fmt.Sprintf(format, args...))
}

// localSuffix is the suffix that makes a local type's name unique in its
// package ("Person·2", docs/design/0033-go-language-gaps.md decision 1).
// '·' cannot occur in a Go identifier; diagnostics show the source name.
var localSuffix = regexp.MustCompile(`·[0-9]+`)

// Add records a diagnostic at an already-resolved position.
func (l *List) Add(pos token.Position, cat, msg string) *Diagnostic {
	msg = localSuffix.ReplaceAllString(msg, "")
	key := fmt.Sprintf("%v|%s|%s", pos, cat, msg)
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	if l.seen[key] {
		return &Diagnostic{} // detached; notes added to it are discarded
	}
	l.seen[key] = true
	l.Items = append(l.Items, Diagnostic{Pos: pos, Category: cat, Msg: msg})
	return &l.Items[len(l.Items)-1]
}

// Note attaches a note to the most recently added diagnostic d.
func (l *List) Note(d *Diagnostic, pos token.Pos, format string, args ...any) {
	if d == nil || len(l.Items) == 0 || d != &l.Items[len(l.Items)-1] {
		return
	}
	d.Notes = append(d.Notes, Note{Pos: l.Fset.Position(pos), Msg: fmt.Sprintf(format, args...)})
}

func (l *List) HasErrors() bool { return len(l.Items) > 0 }

// Sorted returns diagnostics ordered by file, line, column, message.
func (l *List) Sorted() []Diagnostic {
	out := append([]Diagnostic(nil), l.Items...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Pos, out[j].Pos
		if a.Filename != b.Filename {
			return a.Filename < b.Filename
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		return out[i].Msg < out[j].Msg
	})
	return out
}

func (l *List) String() string {
	var parts []string
	for _, d := range l.Sorted() {
		parts = append(parts, d.String())
	}
	return strings.Join(parts, "\n")
}
