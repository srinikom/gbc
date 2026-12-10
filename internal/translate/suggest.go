package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
)

// Directive suggestions in diagnostics (M48 T4, docs/design/0040-go-
// source-mode.md decision 3): a diagnostic that a //gbc: directive
// resolves names the directive and the line to put it above, as
// "add //gbc:NAME args above line N" (or "above FILE:N" in another
// file; a type's directive: "above type T (line N)").
// TestSuggestionsResolve applies each fixture's suggestion and checks
// that the program then translates.

// add is the suggestion text: "add //gbc:X above line N".
func (f Fix) add(diag token.Position) string {
	return "add " + f.Directive + " " + above(token.Position{Filename: f.File, Line: f.Line}, diag)
}

// above names the line a directive goes above, relative to the
// diagnostic's file.
func above(at, diag token.Position) string {
	if at.Filename == diag.Filename {
		return fmt.Sprintf("above line %d", at.Line)
	}
	return fmt.Sprintf("above %s:%d", filepath.Base(at.Filename), at.Line)
}

// lineRef names a line relative to the diagnostic's file: "line N" or
// "FILE:N".
func lineRef(at, diag token.Position) string {
	if at.Filename == diag.Filename {
		return fmt.Sprintf("line %d", at.Line)
	}
	return fmt.Sprintf("%s:%d", filepath.Base(at.Filename), at.Line)
}

// sharedType returns the named type a pointer type points to when it is
// declared in a translated package (so //gbc:shared can be put on it).
func (t *translator) sharedType(ty types.Type) *types.TypeName {
	p, ok := ty.Underlying().(*types.Pointer)
	if !ok {
		return nil
	}
	n, ok := types.Unalias(p.Elem()).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return nil
	}
	for _, f := range t.files {
		if t.fset.Position(f.Pos()).Filename == t.fset.Position(n.Obj().Pos()).Filename {
			if _, isStruct := n.Underlying().(*types.Struct); isStruct {
				return n.Obj()
			}
		}
	}
	return nil
}

// libBorrowAdvice: library methods whose results borrow their receiver,
// with what to keep instead when such a result must outlive it.
var libBorrowAdvice = map[string]string{
	// M76 T4 (0077 decision 7)
	"crypto/ecdh.PrivateKey.PublicKey": "ecdh.PrivateKey.PublicKey returns a borrow of the private key: keep PublicKey().Bytes(), or NewPublicKey of them, instead",
}

// libBorrowHint is the advice of libBorrowAdvice for the library method
// called at pos.
func (t *translator) libBorrowHint(pos token.Pos) string {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return ""
	}
	out := ""
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if out != "" || n == nil || n.Pos() > pos || n.End() <= pos {
			return false
		}
		if c, ok := n.(*ast.CallExpr); ok && c.Pos() == pos {
			if fn := t.calleeFunc(c); fn != nil && fn.Pkg() != nil {
				if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
					rt := recv.Type()
					if p, ok := rt.(*types.Pointer); ok {
						rt = p.Elem()
					}
					if nt, ok := rt.(*types.Named); ok {
						out = libBorrowAdvice[fn.Pkg().Path()+"."+nt.Obj().Name()+"."+fn.Name()]
					}
				}
			}
		}
		return true
	})
	return out
}

// resultBorrowsHint suggests //gbc:result borrows(x) for a return
// statement at pos whose result points into parameter or receiver x.
func (t *translator) resultBorrowsHint(pos token.Pos) (string, Fix) {
	var fd *ast.FuncDecl
	var ret *ast.ReturnStmt
	for _, f := range t.files {
		if f.Pos() > pos || pos > f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil || n.Pos() > pos || pos >= n.End() {
				return false
			}
			switch n := n.(type) {
			case *ast.FuncDecl:
				fd = n
			case *ast.FuncLit:
				fd = nil // a literal's return is not the declaration's
			case *ast.ReturnStmt:
				ret = n
			}
			return true
		})
	}
	if fd == nil || ret == nil || len(ret.Results) != 1 {
		return "", Fix{}
	}
	root := rootIdent(ret.Results[0])
	if root == nil {
		return "", Fix{}
	}
	var params []*ast.Field
	if fd.Recv != nil {
		params = append(params, fd.Recv.List...)
	}
	params = append(params, fd.Type.Params.List...)
	for _, f := range params {
		for _, n := range f.Names {
			if n.Name == root.Name {
				// only what planResultBorrows accepts: a pointer or slice
				// parameter, not generic, not stored or reassigned
				src, _ := t.info.Defs[n].(*types.Var)
				if src == nil || fd.Type.TypeParams != nil || t.escapesOtherwise(fd, src) {
					return "", Fix{}
				}
				switch src.Type().Underlying().(type) {
				case *types.Slice, *types.Pointer:
				default:
					return "", Fix{}
				}
				at := t.fset.Position(fd.Pos())
				fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:result borrows(" + n.Name + ")"}
				return fix.add(t.fset.Position(pos)) + " to return a borrow of " + n.Name, fix
			}
		}
	}
	return "", Fix{}
}

// rootIdent is the variable an expression such as &x.f[i] or x[a:b]
// reaches into.
func rootIdent(e ast.Expr) *ast.Ident {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x
		case *ast.UnaryExpr:
			if x.Op != token.AND {
				return nil
			}
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return nil
		}
	}
}

var unsupportedRe = regexp.MustCompile(`^(?:(\w+\.\w+) is not supported|undefined: (\w+\.\w+))`)

// unsupportedHint suggests //gbc:unsupported for a library feature GBC
// lacks, used in a function other than main or init: if the program
// never calls that function, the directive lets the rest compile (T16).
func (t *translator) unsupportedHint(pos token.Pos, msg string) (string, Fix) {
	m := unsupportedRe.FindStringSubmatch(msg)
	if m == nil {
		return "", Fix{}
	}
	what := m[1] + m[2]
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || pos < fd.Pos() || pos >= fd.End() {
				continue
			}
			if fd.Recv == nil && (fd.Name.Name == "main" || fd.Name.Name == "init") {
				return "", Fix{}
			}
			at := t.fset.Position(fd.Pos())
			fix := Fix{File: at.Filename, Line: at.Line, Directive: fmt.Sprintf("//gbc:unsupported %q", "uses "+what)}
			return "if the program never calls " + fd.Name.Name + ", " + fix.add(t.fset.Position(pos)), fix
		}
	}
	return "", Fix{}
}
