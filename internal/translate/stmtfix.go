package translate

import (
	"go/ast"

	"gbc/internal/directive"
	"regexp"
	"strconv"
)

// Statement directives (//gbc:clone, //gbc:take) apply to the statement
// directly below them. A suggestion to put one above a line where no
// statement starts (a type, function or field declaration: a borrowing
// struct stored in a slice type, say) would be rejected as misplaced,
// and gbc translate -w would insert it anyway. dropMisplacedFixes removes
// such suggestions from the errors (found by make ecosystem, M50 T13).

var (
	stmtFixRe = regexp.MustCompile(` \(add (//gbc:(?:clone|take)) above (?:line \d+|\S+:\d+)[^)]*\)`)
	stmtAltLn = regexp.MustCompile(`, or //gbc:(?:clone|take) above line (\d+) to [a-z]+`)
)

func (t *translator) dropMisplacedFixes(res *Result) {
	for i := range res.Errors {
		d := &res.Errors[i]
		if f := d.Fix; f.Directive == "//gbc:clone" || f.Directive == "//gbc:take" {
			if !t.stmtStartsAt(f.File, f.Line) && !(f.Directive == "//gbc:clone" && t.cloneDeclAt(f.File, f.Line)) {
				d.Fix = Fix{}
				d.Msg = stmtFixRe.ReplaceAllLiteralString(d.Msg, "")
			}
		}
		// the clone alternative offered next to another fix (//gbc:shared
		// ..., or //gbc:clone above line N to copy)
		d.Msg = stmtAltLn.ReplaceAllStringFunc(d.Msg, func(s string) string {
			n, _ := strconv.Atoi(stmtAltLn.FindStringSubmatch(s)[1])
			if t.stmtStartsAt(d.Pos.Filename, n) {
				return s
			}
			return ""
		})
	}
}

// stmtStartsAt reports whether a statement inside a function body starts
// on line n of the input file named file.
func (t *translator) stmtStartsAt(file string, n int) bool {
	k := t.fileByName(file)
	if k < 0 {
		return true // not an input file: leave the suggestion alone
	}
	found := false
	ast.Inspect(t.files[k], func(x ast.Node) bool {
		if found || x == nil {
			return false
		}
		if t.fset.Position(x.Pos()).Line > n || t.fset.Position(x.End()).Line < n {
			return false
		}
		if s, ok := x.(ast.Stmt); ok {
			if _, block := s.(*ast.BlockStmt); !block && t.fset.Position(s.Pos()).Line == n && t.inFuncBody(k, s) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// inFuncBody reports whether statement s of file k is inside a function
// body (or a function literal's).
func (t *translator) inFuncBody(k int, s ast.Stmt) bool {
	for _, d := range t.files[k].Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil && fd.Body.Pos() < s.Pos() && s.End() <= fd.Body.End() {
			return true
		}
	}
	return false // package level (a variable initializer)
}

// cloneDeclAt reports whether a struct field or type declaration, a
// target of //gbc:clone (0073 decision 2), is on line n of file.
func (t *translator) cloneDeclAt(file string, n int) bool {
	k := t.fileByName(file)
	if k < 0 {
		return false
	}
	_, kind := t.hintTarget(t.files[k], n)
	return kind == directive.Field || kind == directive.TypeSpec
}
