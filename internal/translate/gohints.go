package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

// GBC's checker suggests fixes in GBC syntax (take(...), clone(...),
// &c.Inc, &func...): right for GBC input, but Go input cannot write
// them. goAdvice rewrites those suggestions of a diagnostic in a
// translated Go file into the Go-side fix (a //gbc: directive, removing
// //gbc:move, or a //go:build gbc file), keeping the checker's words
// before them. pos is the diagnostic's Go position.
func (t *translator) goAdvice(msg string, pos token.Pos) string {
	copyIt := "//gbc:clone on the statement copies it"
	takeIt := "//gbc:take on the statement leaves a zero value"
	either := "//gbc:take on the statement leaves a zero value, //gbc:clone copies it"
	if t.moveSite(pos) {
		copyIt = "remove //gbc:move to copy it"
		takeIt = "write //gbc:take instead of //gbc:move to leave a zero value"
		either = takeIt + ", or " + copyIt
	}
	for _, r := range []struct{ old, new string }{
		// a move out of a borrowed place (borrow moveHint)
		{"(use take(...) to leave a zero value, or clone(...))", "(" + either + ")"},
		{"(use take(...) on a mutview to leave a zero value, or clone(...))", "(" + either + ")"},
		{"(use take(...) to leave a zero value)", "(" + takeIt + ")"},
		{"(use take(...) on a mutview to leave a zero value)", "(" + takeIt + ")"},
		{"(use clone(...))", "(" + copyIt + ")"},
		// a move out of an rc/arc handle
		{"; use clone(...))", "; " + copyIt + ")"},
		// a move out of a package-level variable
		{"(borrow it, or copy it with clone(...))", "(" + copyIt + ")"},
		// an append to a view
		{"append to the owning slice, or clone(...) it first", "append to the owning slice, or copy it first (//gbc:clone on the statement that makes it)"},
	} {
		msg = strings.Replace(msg, r.old, r.new, 1)
	}
	if m := globalMoveRe.FindStringSubmatchIndex(msg); m != nil {
		msg = msg[:m[0]] + "(" + copyIt + ")" + msg[m[1]:]
	}
	if m := entryMoveRe.FindStringSubmatchIndex(msg); m != nil {
		msg = msg[:m[0]] + "; " + copyIt + msg[m[1]:]
	}
	if m := captureMoveRe.FindStringSubmatch(msg); m != nil {
		msg = strings.Replace(msg, m[0], "; "+strings.TrimSuffix(copyIt, "it")+m[1], 1)
	}
	if m := methodValueRe.FindStringSubmatch(msg); m != nil {
		msg = strings.Replace(msg, m[0], fmt.Sprintf("; %s would be an owning method value, which Go input cannot write: call %s(...) where it is needed, or move this code to a //go:build gbc file", m[1], m[1]), 1)
	}
	if m := consumingValueRe.FindStringSubmatch(msg); m != nil {
		// a method value of a //gbc:recv own method (0044 decision 4)
		msg = strings.Replace(msg, m[0], "is taken by value (//gbc:recv own): every call of a method value would consume it; call the method directly", 1)
	}
	if m := consumingIfaceRe.FindStringSubmatch(msg); m != nil {
		// a //gbc:recv own method as an interface method (0044 decision 3)
		msg = strings.Replace(msg, m[0], fmt.Sprintf("%s.%s consumes its receiver (//gbc:recv own); an interface call borrows it", m[2], m[1]), 1)
	}
	msg = strings.Replace(msg, "; write &func(...) {...} for an owning closure", "; the closure would have to own what it captures, which Go input cannot state here: restructure it, or move this code to a //go:build gbc file", 1)
	if strings.HasPrefix(msg, "%w needs an owned error (move it, or wrap clone(...))") {
		adv := "pass an error the function owns"
		if v := t.paramAt(pos); v != nil {
			adv = fmt.Sprintf("pin %s owned with //gbc:param %s=own on %s", v.Name(), v.Name(), t.paramFunc(v).Name.Name)
		}
		msg = strings.Replace(msg, "(move it, or wrap clone(...))", "("+adv+")", 1)
	}
	return msg
}

var (
	globalMoveRe  = regexp.MustCompile(`\(borrow it with &\S+, or copy it with clone\(\S+\)\)`)
	entryMoveRe   = regexp.MustCompile(`; borrow it with &\S+, or clone\(\S+\)`)
	captureMoveRe = regexp.MustCompile(`; use clone\((\w+)\)(?: or take\(\w+\))?`)
	methodValueRe = regexp.MustCompile(`; write &(\S+) for an owning method value`)
	// GBC's types.Implements: a by-value receiver of a non-Copy type
	consumingValueRe = regexp.MustCompile(`is taken by value \(use a ref\[\S+\] receiver\)`)
	consumingIfaceRe = regexp.MustCompile(`method (\w+) takes its receiver of non-copyable type (\S+) by value; use a ref\[\S+\] or mut\[\S+\] receiver`)
)

// paramAt: the parameter of a declared function named by the
// identifier at pos, or nil.
func (t *translator) paramAt(pos token.Pos) *types.Var {
	i := t.fileIndex(pos)
	if i < 0 {
		return nil
	}
	var v *types.Var
	ast.Inspect(t.files[i], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Pos() == pos {
			if u, ok := t.info.Uses[id].(*types.Var); ok && t.paramFunc(u) != nil {
				v = u
			}
		}
		return v == nil
	})
	return v
}
