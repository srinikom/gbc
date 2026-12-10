package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// //gbc:closer on a Close method (M48 T15, docs/design/0040-go-source-mode.md
// Q3): Close becomes the type's destructor. The struct gets a hidden
// closed flag, Close returns at once when it is set (so calling it twice
// closes once) and sets it, and a generated Drop calls Close when the
// value goes away without it: at the end of its scope, on an early
// return, or while a panic unwinds. Close must have a pointer receiver
// and return nothing or one error; the type must be a non-generic
// struct without a method named Drop.

type closerPlan struct {
	typ   *types.TypeName
	spec  *ast.TypeSpec
	close *ast.FuncDecl
	recv  string // the receiver's name
	field string // the hidden closed flag
	// arc: the type is shared through arc handles (//gbc:shared arc,
	// sharedarc.go; a WaitGroup struct, countingwg.go): Close takes a
	// shared receiver, the flag is an atomic.Bool, and Drop runs when
	// the last handle drops (M80 T3)
	arc bool
}

// planCloser runs after planPins (it pins Close's receiver mutable).
func (t *translator) planCloser() {
	t.closers = nil
	t.closerDefers = nil
	for i, d := range t.directives {
		if d.Name != "closer" {
			continue
		}
		fd, ok := d.Node.(*ast.FuncDecl)
		if !ok || fd.Recv == nil || fd.Body == nil {
			continue
		}
		t.dirUsed[i] = true
		rf := fd.Recv.List[0]
		star, ok := rf.Type.(*ast.StarExpr)
		if !ok {
			t.dirErrorf(d, "Close needs a pointer receiver: it records that the value is closed")
			continue
		}
		if len(rf.Names) == 0 || rf.Names[0].Name == "_" {
			t.dirErrorf(d, "name Close's receiver")
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if !ok {
			t.dirErrorf(d, "not supported on generic types")
			continue
		}
		obj, _ := t.info.Uses[id].(*types.TypeName)
		st, isStruct := obj.Type().Underlying().(*types.Struct)
		if obj == nil || !isStruct {
			t.dirErrorf(d, "%s is not a struct", id.Name)
			continue
		}
		sig := t.info.Defs[fd.Name].Type().(*types.Signature)
		if sig.Params().Len() != 0 || sig.Results().Len() > 1 ||
			sig.Results().Len() == 1 && !types.Identical(sig.Results().At(0).Type(), types.Universe.Lookup("error").Type()) {
			t.dirErrorf(d, "Close must take no arguments and return nothing or an error")
			continue
		}
		if m, _, _ := types.LookupFieldOrMethod(types.NewPointer(obj.Type()), true, obj.Pkg(), "Drop"); m != nil {
			t.dirErrorf(d, "%s has a method or field named Drop, which is GBC's destructor", obj.Name())
			continue
		}
		var spec *ast.TypeSpec
		for _, f := range t.files {
			ast.Inspect(f, func(n ast.Node) bool {
				if ts, ok := n.(*ast.TypeSpec); ok && t.info.Defs[ts.Name] == obj {
					spec = ts
				}
				return spec == nil
			})
		}
		if spec == nil {
			t.dirErrorf(d, "%s is declared in another package", obj.Name())
			continue
		}
		field := "closed_"
		for k := 2; ; k++ {
			taken := false
			for j := 0; j < st.NumFields(); j++ {
				taken = taken || st.Field(j).Name() == field
			}
			if !taken {
				break
			}
			field = fmt.Sprintf("closed%d_", k)
		}
		arc := t.arcTypes[obj]
		if v, _ := t.info.Defs[rf.Names[0]].(*types.Var); v != nil && !arc {
			t.pins[v] = mMut // Close sets the flag
		}
		// positional literals would miss the hidden field
		for _, f := range t.files {
			ast.Inspect(f, func(n ast.Node) bool {
				cl, ok := n.(*ast.CompositeLit)
				if !ok || len(cl.Elts) == 0 {
					return true
				}
				if nt, ok := t.typeOf(cl).(*types.Named); ok && nt.Obj() == obj {
					if _, kv := cl.Elts[0].(*ast.KeyValueExpr); !kv {
						t.errorf(cl.Pos(), "use field names in this %s literal (//gbc:closer adds a hidden field)", obj.Name())
					}
				}
				return true
			})
		}
		t.closers = append(t.closers, &closerPlan{typ: obj, spec: spec, close: fd, recv: rf.Names[0].Name, field: field, arc: arc})
		t.planCloserDefers(obj)
	}
}

// planCloserDefers finds the defer x.Close() statements Drop replaces:
// x a local of the function body (not a parameter, not reassigned) and
// the function's first defer, so Drop at the function's end closes x
// where Go's deferred call would, panics included. Others stay deferred
// (a deferred mutating call keeps x borrowed until the function ends).
func (t *translator) planCloserDefers(obj *types.TypeName) {
	if t.closerDefers == nil {
		t.closerDefers = map[*ast.DeferStmt]string{}
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Body == nil {
			continue
		}
		first := true
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			ds, ok := n.(*ast.DeferStmt)
			if !ok {
				return true
			}
			wasFirst := first
			first = false
			se, ok := unparen(ds.Call.Fun).(*ast.SelectorExpr)
			if !ok || se.Sel.Name != "Close" || len(ds.Call.Args) != 0 || !wasFirst {
				return true
			}
			id, ok := unparen(se.X).(*ast.Ident)
			if !ok {
				return true
			}
			v, _ := t.info.Uses[id].(*types.Var)
			if v == nil || !isStructOf(v.Type(), obj) || t.isParamOf(v, fd) || t.isReceiver(v) {
				return true
			}
			// declared in the function body's own statement list
			var decl ast.Node
			for _, st := range fd.Body.List {
				if as, ok := st.(*ast.AssignStmt); ok && as.Tok == token.DEFINE {
					for _, l := range as.Lhs {
						if lid, ok := l.(*ast.Ident); ok && t.info.Defs[lid] == v {
							decl = as
						}
					}
				}
			}
			if decl == nil {
				return true
			}
			for _, u := range t.uses[v] {
				if as, ok := t.parent[u].(*ast.AssignStmt); ok {
					for _, l := range as.Lhs {
						if l == ast.Expr(u) {
							return true // reassigned: Drop would close the old value early
						}
					}
				}
			}
			t.closerDefers[ds] = id.Name
			return true
		})
	}
}

// genCloser adds the flag, the guard in Close and the Drop method.
func (t *translator) genCloser(f *ast.File) {
	fi := t.fileIndex(f.Pos())
	for ds, name := range t.closerDefers {
		if t.fileIndex(ds.Pos()) == fi {
			t.replaceNode(ds, "// "+name+".Close() runs when "+name+" goes out of scope (//gbc:closer)")
		}
	}
	for _, c := range t.closers {
		if t.fileIndex(c.spec.Pos()) == fi {
			st := c.spec.Type.(*ast.StructType)
			fieldLine := "\t" + c.field + " bool // //gbc:closer: Close has run\n"
			if c.arc {
				fieldLine = "\t" + c.field + " " + t.importName(f, "sync/atomic") + ".Bool // //gbc:closer: Close has run (an arc type: set through shared handles)\n"
			}
			if t.fset.Position(st.Fields.Closing).Column > 1 {
				// struct{ name string } on one line: the field needs its own
				fieldLine = "\n" + fieldLine
			}
			t.insertAt(st.Fields.Closing, fieldLine)
		}
		if t.fileIndex(c.close.Pos()) != fi {
			continue
		}
		ret := "return"
		if c.close.Type.Results != nil && len(c.close.Type.Results.List[0].Names) == 0 {
			ret = "return nil"
		}
		r := c.recv
		name := c.typ.Name()
		if bs, ok := t.borrowStructName(c.typ.Type().(*types.Named)); ok {
			name = bs
		}
		if c.arc {
			t.insertAt(c.close.Body.Lbrace+1, fmt.Sprintf("\n\tif %s.%s.Swap(true) {\n\t\t%s\n\t}", r, c.field, ret)+t.afterLbrace(c.close.Body))
			drop := fmt.Sprintf("\n\n// Drop closes a %s the program did not close when its last handle drops (//gbc:closer).\nfunc (%s mut[%s]) Drop() {\n\tif !%s.%s.Load() {\n\t\t%s.Close()\n\t}\n}", c.typ.Name(), r, name, r, c.field, r)
			t.insertAt(c.close.End(), drop)
			continue
		}
		t.insertAt(c.close.Body.Lbrace+1, fmt.Sprintf("\n\tif %s.%s {\n\t\t%s\n\t}\n\t%s.%s = true", r, c.field, ret, r, c.field)+t.afterLbrace(c.close.Body))
		drop := fmt.Sprintf("\n\n// Drop closes a %s the program did not close (//gbc:closer).\nfunc (%s mut[%s]) Drop() {\n\tif !%s.%s {\n\t\t%s.Close()\n\t}\n}", c.typ.Name(), r, name, r, c.field, r)
		t.insertAt(c.close.End(), drop)
	}
}

// importName returns the name file f refers to package path by,
// importing it if f does not.
func (t *translator) importName(f *ast.File, path string) string {
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) == path {
			if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
				return imp.Name.Name
			}
			if imp.Name == nil {
				return path[strings.LastIndex(path, "/")+1:]
			}
		}
	}
	t.ensureImport(f, path)
	return path[strings.LastIndex(path, "/")+1:]
}
