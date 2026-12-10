package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// exec.Cmd's Stdin, Stdout and Stderr own a reader or writer, or borrow
// one for the Cmd's lifetime (docs/design/0072-translator-corpus-gaps-
// 4.md decision 7l). Go's cmd.Stdout = &buf, buf a bytes.Buffer, keeps
// using buf after Run; GBC's field holds exec.Lend(&buf), a writer
// borrowing buf while the Cmd is used (the checker keeps buf borrowed
// until then). Other values (an owned writer, os.Stdout) move in as
// before.
func (t *translator) genCmdStreams(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok != token.ASSIGN || len(x.Lhs) != len(x.Rhs) {
				return true
			}
			for i, l := range x.Lhs {
				if se, ok := unparen(l).(*ast.SelectorExpr); ok && t.cmdWriterField(se.Sel) {
					t.lendBuffer(f, x.Rhs[i])
				}
			}
		case *ast.KeyValueExpr:
			if id, ok := x.Key.(*ast.Ident); ok && t.cmdWriterField(id) {
				t.lendBuffer(f, x.Value)
			}
		}
		return true
	})
}

// cmdWriterField reports whether id names exec.Cmd's Stdout or Stderr.
func (t *translator) cmdWriterField(id *ast.Ident) bool {
	v, ok := t.info.Uses[id].(*types.Var)
	if !ok || !v.IsField() || (v.Name() != "Stdout" && v.Name() != "Stderr") || v.Pkg() == nil || v.Pkg().Path() != "os/exec" {
		return false
	}
	return true
}

// lendBuffer writes exec.Lend(&buf) for e = &buf, buf a bytes.Buffer.
func (t *translator) lendBuffer(f *ast.File, e ast.Expr) {
	u, ok := unparen(e).(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return
	}
	nt, ok := t.typeOf(u.X).(*types.Named)
	if !ok || nt.Obj().Pkg() == nil || nt.Obj().Pkg().Path() != "bytes" || nt.Obj().Name() != "Buffer" {
		return
	}
	t.wrapNode(e, t.importName(f, "os/exec")+".Lend(", ")", lvAdapt)
}

// genCopyStrings writes Go's copy(dst, s) of a string's bytes as
// copy(dst, []byte(s)) (0072 decision 7m): GBC's copy takes a slice,
// array or view source; the conversion copies the string's bytes once
// more, into a temporary dropped after the statement.
func (t *translator) genCopyStrings(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		if b, ok := t.builtinName(call); !ok || b != "copy" {
			return true
		}
		if tb, ok := t.typeOf(call.Args[1]).Underlying().(*types.Basic); ok && tb.Info()&types.IsString != 0 {
			t.wrapNode(call.Args[1], "[]byte(", ")", lvAdapt)
		}
		return true
	})
}
