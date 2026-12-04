// Package directive collects //gbc: directives from Go source
// (docs/design/0040-go-source-mode.md decision 3): comments of the form
// //gbc:NAME args placed on the lines directly above a declaration,
// field, interface method or statement, or at the end of its first line;
// a "// comment" after the arguments is ignored. Collect parses and
// attaches them; Validate checks them against the catalog (decision 4).
package directive

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// Prefix starts every directive comment, with no space after //.
const Prefix = "//gbc:"

// Kind is what a directive is attached to.
type Kind int

const (
	Func      Kind = iota + 1 // a function or method declaration (*ast.FuncDecl)
	TypeSpec                  // a type declaration (*ast.TypeSpec)
	ValueSpec                 // a var or const declaration (*ast.ValueSpec)
	Field                     // a struct field (*ast.Field)
	Method                    // an interface method (*ast.Field in an interface)
	Stmt                      // a statement (ast.Stmt)
)

func (k Kind) String() string {
	switch k {
	case Func:
		return "function"
	case TypeSpec:
		return "type"
	case ValueSpec:
		return "variable or constant"
	case Field:
		return "field"
	case Method:
		return "interface method"
	case Stmt:
		return "statement"
	}
	return "?"
}

// Directive is one //gbc: comment and what it is attached to.
type Directive struct {
	Name string   // after //gbc:, e.g. "param"
	Args []string // space-separated; a "quoted" argument is unquoted
	Pos  token.Pos
	Kind Kind
	// Node is the declaration, spec, field or statement: *ast.FuncDecl,
	// *ast.TypeSpec, *ast.ValueSpec, *ast.Field or an ast.Stmt.
	Node ast.Node
	// Hint is "gbc.hints:LINE" for a directive given by a hints file
	// (M50 T6) rather than a comment; Pos is then its target's position
	Hint string
	// siblings are the names of the fields of a Field target's struct
	siblings []string
}

// SetSiblings records the field names of a Field target's struct, for
// Validate's //gbc:guards check (hints, M50 T6).
func (d *Directive) SetSiblings(names []string) { d.siblings = names }

func (d Directive) String() string {
	s := Prefix + d.Name
	for _, a := range d.Args {
		if strings.ContainsAny(a, " \t\"") || a == "" {
			a = strconv.Quote(a)
		}
		s += " " + a
	}
	return s
}

// Error is a directive that cannot be parsed or attached.
type Error struct {
	Pos token.Pos
	Msg string
}

func (e Error) Error() string { return e.Msg }

// target is a node a directive can attach to, with its first line.
type target struct {
	node     ast.Node
	kind     Kind
	line     int // of its start
	end      token.Pos
	siblings []string // a field's struct's field names
}

// Collect returns the directives of f in source order, and an error for
// each //gbc: comment it cannot parse or attach: one inside an
// expression, or one not directly above (or at the end of the first
// line of) a declaration, field, interface method or statement.
func Collect(fset *token.FileSet, f *ast.File) ([]Directive, []Error) {
	var targets []target
	add := func(n ast.Node, k Kind) {
		targets = append(targets, target{node: n, kind: k, line: fset.Position(n.Pos()).Line, end: n.End()})
	}
	// exprs are the spans of expressions outside function bodies' and
	// composite types' own statements and fields: a directive there is
	// inside an expression
	type span struct{ pos, end token.Pos }
	var exprs []span
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		var parent ast.Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		stack = append(stack, n)
		switch n := n.(type) {
		case *ast.FuncDecl:
			add(n, Func)
		case *ast.GenDecl:
			if len(n.Specs) == 1 && !n.Lparen.IsValid() {
				// type T ... / var x ...: the spec starts after the keyword
				switch s := n.Specs[0].(type) {
				case *ast.TypeSpec:
					targets = append(targets, specAt(fset, n, s, TypeSpec))
				case *ast.ValueSpec:
					targets = append(targets, specAt(fset, n, s, ValueSpec))
				}
			}
		case *ast.TypeSpec:
			if d, ok := parent.(*ast.GenDecl); ok && d.Lparen.IsValid() {
				add(n, TypeSpec)
			}
		case *ast.ValueSpec:
			if d, ok := parent.(*ast.GenDecl); ok && d.Lparen.IsValid() {
				add(n, ValueSpec)
			}
		case *ast.Field:
			if _, ok := parent.(*ast.FieldList); ok && len(stack) >= 3 {
				switch st := stack[len(stack)-3].(type) {
				case *ast.StructType:
					add(n, Field)
					for _, sf := range st.Fields.List {
						for _, nm := range sf.Names {
							targets[len(targets)-1].siblings = append(targets[len(targets)-1].siblings, nm.Name)
						}
					}
				case *ast.InterfaceType:
					if _, isFunc := n.Type.(*ast.FuncType); isFunc && len(n.Names) > 0 {
						add(n, Method)
					}
				}
			}
		case ast.Stmt:
			switch n.(type) {
			case *ast.BlockStmt, *ast.EmptyStmt:
			default:
				if _, inCase := parent.(*ast.CaseClause); inCase || isStmtListParent(parent) {
					add(n, Stmt)
				}
			}
		}
		if e, ok := n.(ast.Expr); ok {
			switch n.(type) {
			case *ast.FuncLit, *ast.StructType, *ast.InterfaceType, *ast.FuncType:
				// their bodies and field lists hold statements, fields and
				// parameters (a directive among parameters is misplaced, not
				// inside an expression)
			default:
				if !isTypeOfSpec(parent, n) {
					exprs = append(exprs, span{e.Pos(), e.End()})
				}
			}
		}
		return true
	})
	// a directive in a function literal's body or a struct type's fields
	// is not inside the enclosing expression: subtract those spans
	var holes []span
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			holes = append(holes, span{n.Body.Lbrace + 1, n.Body.Rbrace})
		case *ast.StructType:
			holes = append(holes, span{n.Fields.Opening + 1, n.Fields.Closing})
		case *ast.InterfaceType:
			holes = append(holes, span{n.Methods.Opening + 1, n.Methods.Closing})
		}
		return true
	})
	inExpr := func(p token.Pos) bool {
		in := false
		var best span
		for _, s := range exprs {
			if s.pos <= p && p < s.end && (!in || s.end-s.pos < best.end-best.pos) {
				in, best = true, s
			}
		}
		if !in {
			return false
		}
		for _, h := range holes {
			// a hole inside the innermost expression around p frees it
			if h.pos <= p && p < h.end && best.pos <= h.pos && h.end <= best.end {
				return false
			}
		}
		return true
	}
	// the outermost target starting on line (trailing: before the
	// comment)
	outermost := func(line int, before token.Pos) *target {
		var best *target
		for i := range targets {
			t := &targets[i]
			if t.line != line || (before.IsValid() && t.node.Pos() >= before) {
				continue
			}
			if best == nil || t.node.Pos() < best.node.Pos() || t.node.Pos() == best.node.Pos() && t.end > best.end {
				best = t
			}
		}
		return best
	}

	var dirs []Directive
	var errs []Error
	for _, g := range f.Comments {
		for i, c := range g.List {
			if !strings.HasPrefix(c.Text, Prefix) {
				continue
			}
			name, args, err := parse(c.Text)
			if err != "" {
				errs = append(errs, Error{c.Pos(), err})
				continue
			}
			line := fset.Position(c.Pos()).Line
			var t *target
			expr := inExpr(c.Pos())
			switch {
			case expr:
				// inside an expression, even at the end of a target's line
			case outermost(line, c.Pos()) != nil:
				t = outermost(line, c.Pos()) // at the end of the target's first line
			case prevOnLine(fset, f, g, i, line):
				// after code on its line that is no target
			case lineAfterGroup(fset, g, i):
				t = outermost(fset.Position(g.End()).Line+1, token.NoPos)
			}
			if t == nil {
				msg := fmt.Sprintf("misplaced directive %s%s: put it on the line directly above a declaration, field, interface method or statement, or at the end of its first line", Prefix, name)
				if expr {
					msg = fmt.Sprintf("directive %s%s inside an expression: directives apply to a declaration, field, interface method or statement", Prefix, name)
				}
				errs = append(errs, Error{c.Pos(), msg})
				continue
			}
			dirs = append(dirs, Directive{Name: name, Args: args, Pos: c.Pos(), Kind: t.kind, Node: t.node, siblings: t.siblings})
		}
	}
	sort.SliceStable(dirs, func(i, j int) bool { return dirs[i].Pos < dirs[j].Pos })
	sort.SliceStable(errs, func(i, j int) bool { return errs[i].Pos < errs[j].Pos })
	return dirs, errs
}

// specAt is the target of the only spec of an unparenthesized GenDecl:
// the declaration's line (where "type" or "var" is).
func specAt(fset *token.FileSet, d *ast.GenDecl, s ast.Node, k Kind) target {
	return target{node: s, kind: k, line: fset.Position(d.Pos()).Line, end: d.End()}
}

// isStmtListParent reports whether n holds a statement list.
func isStmtListParent(n ast.Node) bool {
	switch n.(type) {
	case *ast.BlockStmt, *ast.CommClause, *ast.LabeledStmt:
		return true
	}
	return false
}

// isTypeOfSpec reports whether n is the type of a type declaration (a
// struct or interface type is handled by its own case).
func isTypeOfSpec(parent, n ast.Node) bool {
	ts, ok := parent.(*ast.TypeSpec)
	return ok && ts.Type == n
}

// prevOnLine reports whether something other than comments precedes
// comment i of g on its line: a trailing directive after code that is no
// target (inside a multi-line expression, after a closing brace).
func prevOnLine(fset *token.FileSet, f *ast.File, g *ast.CommentGroup, i, line int) bool {
	if i > 0 {
		return false // the group's earlier comments are on earlier lines
	}
	col := fset.Position(g.List[0].Pos()).Column
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil || found {
			return false
		}
		if _, ok := n.(*ast.CommentGroup); ok {
			return false
		}
		if _, ok := n.(*ast.Comment); ok {
			return false
		}
		if n.Pos().IsValid() && n.Pos() < g.Pos() && fset.Position(n.End()).Line >= line {
			e := fset.Position(n.End())
			if e.Line == line && e.Column <= col {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// lineAfterGroup reports whether comment i of g is in the run of
// comments that ends the group on consecutive lines, so the line after
// the group is directly below it.
func lineAfterGroup(fset *token.FileSet, g *ast.CommentGroup, i int) bool {
	for j := i; j+1 < len(g.List); j++ {
		if fset.Position(g.List[j+1].Pos()).Line != fset.Position(g.List[j].End()).Line+1 {
			return false
		}
	}
	return true
}

// parse splits a directive comment into its name and arguments; a
// non-empty message on a malformed one.
func parse(text string) (string, []string, string) {
	rest := strings.TrimPrefix(text, Prefix)
	name := rest
	if i := strings.IndexAny(rest, " \t"); i >= 0 {
		name, rest = rest[:i], rest[i:]
	} else {
		rest = ""
	}
	if name == "" {
		return "", nil, "directive " + Prefix + " has no name"
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return "", nil, fmt.Sprintf("bad directive name %q: lower-case letters, digits and _", name)
		}
	}
	var args []string
	for rest = strings.TrimSpace(rest); rest != ""; rest = strings.TrimSpace(rest) {
		if strings.HasPrefix(rest, "//") {
			break // a comment after the directive
		}
		if rest[0] == '"' || rest[0] == '`' {
			q, err := strconv.QuotedPrefix(rest)
			if err != nil {
				return "", nil, fmt.Sprintf("directive %s%s: unterminated string", Prefix, name)
			}
			s, _ := strconv.Unquote(q)
			args = append(args, s)
			rest = rest[len(q):]
			if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
				return "", nil, fmt.Sprintf("directive %s%s: space expected after %s", Prefix, name, q)
			}
			continue
		}
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			end = len(rest)
		}
		args = append(args, rest[:end])
		rest = rest[end:]
	}
	return name, args, ""
}
