package translate

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"path/filepath"
	"strconv"
)

// runtime.Caller (docs/design/0072-translator-corpus-gaps-4.md decision
// 11, M94 T17): GBC records no call frames, so runtime.Caller(0) is
// resolved where it is written: it becomes runtime.CallerSite(name,
// file, line) with the enclosing function's name in Go's path/pkg.Func
// form (methods (*T).M or T.M, init.N, closures funcN), the
// file's absolute path and the line. runtime.Caller(skip) for any other
// skip stays a call of runtime.Caller, which reports no caller (ok ==
// false); -explain lists it (t.callerSkips).

// genCallers rewrites the runtime.Caller(0) calls of file f.
func (t *translator) genCallers(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		fn := t.calleeFunc(call)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "runtime" || fn.Name() != "Caller" {
			return true
		}
		sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if tv, ok := t.info.Types[call.Args[0]]; !ok || tv.Value == nil || constant.Sign(tv.Value) != 0 {
			if t.callerSkips == nil {
				t.callerSkips = map[token.Pos]string{}
			}
			t.callerSkips[call.Pos()] = "runtime.Caller(" + t.srcOf(call.Args[0]) + ") reports no caller (ok == false): GBC records no call frames, so only runtime.Caller(0) is resolved (where it is written)"
			return true
		}
		pos := t.fset.Position(call.Pos())
		file := pos.Filename
		if abs, err := filepath.Abs(file); err == nil {
			file = abs
		}
		t.replaceNode(call, fmt.Sprintf("%s.CallerSite(%s, %s, %d)", t.srcOf(sel.X), strconv.Quote(t.callerName(f, call)), strconv.Quote(file), pos.Line))
		return true
	})
}

// callerName is the Go name (path/pkg.Func) of the function containing n.
func (t *translator) callerName(f *ast.File, n ast.Node) string {
	pkg := "main"
	if fi := t.fileIndex(f.Pos()); fi >= 0 {
		if p := t.pkgs[t.pkgOfFile[fi]]; p.Name() != "main" {
			pkg = p.Path()
		}
	}
	// the enclosing literals, innermost first, and the declaration
	var lits []*ast.FuncLit
	var decl *ast.FuncDecl
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		switch x := p.(type) {
		case *ast.FuncLit:
			lits = append(lits, x)
		case *ast.FuncDecl:
			decl = x
		}
	}
	name := "init" // a package-level initializer
	var scope ast.Node = f
	if decl != nil {
		scope = decl.Body
		name = decl.Name.Name
		switch {
		case decl.Recv != nil && len(decl.Recv.List) == 1:
			rt := decl.Recv.List[0].Type
			if ix, ok := rt.(*ast.IndexExpr); ok {
				rt = ix.X
			}
			if st, ok := rt.(*ast.StarExpr); ok {
				x := st.X
				if ix, ok := x.(*ast.IndexExpr); ok {
					x = ix.X
				}
				name = "(*" + t.srcOf(x) + ")." + name
			} else {
				name = t.srcOf(rt) + "." + name
			}
		case name == "init":
			name = "init." + strconv.Itoa(t.initIndex(decl))
		}
	}
	// closures (Go 1.26): numbered funcN in source order over the whole
	// declaration; a closure inside another is named after it:
	// main.main.func1, then main.main.main.func1.func2
	full := pkg + "." + name
	for i := len(lits) - 1; i >= 0; i-- {
		n := ".func" + strconv.Itoa(t.litIndex(scope, lits[i]))
		if i == len(lits)-1 {
			full += n
		} else {
			full = pkg + "." + full + n
		}
	}
	return full
}

// litIndex is the 1-based preorder index of fl among the function
// literals inside scope (nested ones included).
func (t *translator) litIndex(scope ast.Node, fl *ast.FuncLit) int {
	k, at := 0, 0
	ast.Inspect(scope, func(m ast.Node) bool {
		if x, ok := m.(*ast.FuncLit); ok && m != scope {
			k++
			if x == fl {
				at = k
			}
		}
		return at == 0
	})
	return at
}

// initIndex is Go's number of an init function: its index among the
// package's init functions, files in order.
func (t *translator) initIndex(decl *ast.FuncDecl) int {
	fi := t.fileIndex(decl.Pos())
	k := 0
	for i, f := range t.files {
		if fi < 0 || t.pkgOfFile[i] != t.pkgOfFile[fi] {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "init" {
				if fd == decl {
					return k
				}
				k++
			}
		}
	}
	return k
}
