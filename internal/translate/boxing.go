package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Interface boxing (docs/design/0016-translator.md): a GBC interface value
// owns a heap value, so a value converted to an interface must be a box.
// Composite literals become &T{...}; other values are moved into a box by
// a generated helper (_box_T(v)).

// ifaceTarget returns the interface type that expression e is implicitly
// converted to by its context, or nil.
func (t *translator) ifaceTarget(e ast.Expr) types.Type {
	var n ast.Node = e
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	var target types.Type
	switch p := t.parent[n].(type) {
	case *ast.AssignStmt:
		if p.Tok == token.ASSIGN && len(p.Lhs) == len(p.Rhs) {
			for i, r := range p.Rhs {
				if r == n {
					target = t.typeOf(p.Lhs[i])
				}
			}
		}
	case *ast.ValueSpec:
		if p.Type != nil {
			target = t.typeOf(p.Type)
		}
	case *ast.ReturnStmt:
		if sig := t.enclosingSig(p); sig != nil && sig.Results().Len() == len(p.Results) {
			for i, r := range p.Results {
				if r == n {
					target = sig.Results().At(i).Type()
				}
			}
		}
	case *ast.SendStmt:
		if p.Value == n {
			if ch, ok := t.typeOf(p.Chan).Underlying().(*types.Chan); ok {
				target = ch.Elem()
			}
		}
	case *ast.CompositeLit:
		switch u := t.typeOf(p).Underlying().(type) {
		case *types.Slice:
			target = u.Elem()
		case *types.Array:
			target = u.Elem()
		case *types.Struct:
			for i, el := range p.Elts {
				if el == n && i < u.NumFields() {
					target = u.Field(i).Type()
				}
			}
		}
	case *ast.KeyValueExpr:
		if p.Value != n {
			return nil
		}
		cl, ok := t.parent[p].(*ast.CompositeLit)
		if !ok {
			return nil
		}
		switch u := t.typeOf(cl).Underlying().(type) {
		case *types.Map:
			target = u.Elem()
		case *types.Slice:
			target = u.Elem()
		case *types.Array:
			target = u.Elem()
		case *types.Struct:
			if id, ok := p.Key.(*ast.Ident); ok {
				if fv, ok := t.info.Uses[id].(*types.Var); ok {
					target = fv.Type()
				}
			}
		}
	case *ast.CallExpr:
		i := argIndex(p, n.(ast.Expr))
		if i < 0 {
			return nil
		}
		if b, ok := t.builtinName(p); ok {
			if b == "append" && i > 0 && !p.Ellipsis.IsValid() {
				if s, ok := t.typeOf(p.Args[0]).Underlying().(*types.Slice); ok {
					target = s.Elem()
				}
			}
			break
		}
		if tv, ok := t.info.Types[p.Fun]; ok && tv.IsType() {
			target = tv.Type // explicit conversion Shape(c)
			break
		}
		if fn := t.calleeFunc(p); fn != nil && !t.local(fn.Pkg()) {
			return nil // fmt and the library take values as they are
		}
		sig, ok := t.typeOf(p.Fun).Underlying().(*types.Signature)
		if !ok {
			return nil
		}
		np := sig.Params().Len()
		switch {
		case sig.Variadic() && i >= np-1 && !p.Ellipsis.IsValid():
			target = sig.Params().At(np - 1).Type().(*types.Slice).Elem()
		case i < np:
			target = sig.Params().At(i).Type()
		}
	}
	if target == nil {
		return nil
	}
	if !isIfaceType(target) {
		return nil
	}
	return target
}

func (t *translator) enclosingSig(n ast.Node) *types.Signature {
	for ; n != nil; n = t.parent[n] {
		switch f := n.(type) {
		case *ast.FuncLit:
			s, _ := t.typeOf(f).(*types.Signature)
			return s
		case *ast.FuncDecl:
			if fn, ok := t.info.Defs[f.Name].(*types.Func); ok {
				return fn.Type().(*types.Signature)
			}
			return nil
		}
	}
	return nil
}

// genBoxing boxes values converted to interfaces in one file.
func (t *translator) genBoxing(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		switch e.(type) {
		case *ast.ParenExpr, *ast.KeyValueExpr:
			return true
		}
		if t.fuzzDone[e] {
			return true // adapted by genFuzz (fuzz.go)
		}
		tv, ok := t.info.Types[e]
		if !ok || tv.IsType() || tv.Type == nil || tv.IsNil() {
			return true
		}
		ty := tv.Type
		if isIfaceType(ty) {
			return true
		}
		if _, isPtr := ty.(*types.Pointer); isPtr {
			return true
		}
		if b, ok := ty.(*types.Basic); ok && b.Info()&types.IsUntyped != 0 {
			ty = types.Default(ty)
		}
		if b, ok := ty.Underlying().(*types.Basic); ok && b.Info()&(types.IsBoolean|types.IsNumeric|types.IsString) != 0 {
			return true // GBC boxes booleans, numbers and strings itself (0019)
		}
		if t.ifaceTarget(e) == nil {
			return true
		}
		if t.borrowedIfaceArg(e) {
			return true // the argument is borrowed as ref[I] / mut[I] (0005), not boxed
		}
		if cl, ok := unparen(e).(*ast.CompositeLit); ok && cl.Type != nil {
			t.wrapNode(e, "&", "", lvClone+1)
			return true
		}
		name := t.boxHelper(ty)
		t.wrapNode(e, name+"(", ")", lvClone+1)
		return true
	})
}

// boxHelper returns the name of the helper that moves a value of type ty
// into a new box, generating it once.
func (t *translator) boxHelper(ty types.Type) string {
	gt := t.gbcType(ty)
	var b strings.Builder
	for _, r := range gt {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	name := "_box_" + b.String()
	t.addHelper(name, fmt.Sprintf("func %s(v %s) *%s {\n\tp := new(%s)\n\t*p = v\n\treturn p\n}\n", name, gt, gt, gt))
	return name
}

// addHelper records a generated helper in the file being generated
// (0031 decision 6: helpers live in the package that uses them, written
// with that file's import names); a package gets each helper once. A
// helper in a !gbc twin does not count for the package's other files:
// GBC compiles the gbc-tagged twin instead.
func (t *translator) addHelper(name, text string) {
	if t.boxes == nil {
		t.boxes = map[int]map[string]string{}
	}
	f := max(t.curFile, 0)
	for fi, hs := range t.boxes {
		if _, ok := hs[name]; ok && t.pkgOfFile[fi] == t.pkgOfFile[f] && (!notGBCFile(t.files[fi]) || notGBCFile(t.files[f])) {
			return
		}
	}
	if t.boxes[f] == nil {
		t.boxes[f] = map[string]string{}
	}
	t.boxes[f][name] = text
}

// boxHelpers renders the generated helpers of one file (appended to it).
func (t *translator) boxHelpers(file int) string {
	hs := t.boxes[file]
	if len(hs) == 0 {
		return ""
	}
	names := make([]string, 0, len(hs))
	for n := range hs {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("\n// Generated by gbc translate: interface values own a box.\n")
	for _, n := range names {
		b.WriteString("\n" + hs[n])
	}
	return b.String()
}

// borrowedIfaceArg reports whether e, an addressable value converted to an
// interface, is an argument for a parameter of a translated function that
// borrows it (mode ref or mut): GBC converts &x / mut(x) to ref[I] /
// mut[I] (0005), so the call adapts it like any borrowed argument.
func (t *translator) borrowedIfaceArg(e ast.Expr) bool {
	var n ast.Node = e
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	call, ok := t.parent[n].(*ast.CallExpr)
	if !ok {
		return false
	}
	switch x := unparen(e).(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
	case *ast.CompositeLit:
		// T{...}: hoisted into a temporary that is borrowed, like a
		// variable (boxing it as well gave &&_t1)
		if x.Type == nil {
			return false
		}
	default:
		return false // a temporary: boxed
	}
	fn := t.calleeFunc(call)
	if fn == nil || !t.local(fn.Pkg()) {
		return false
	}
	sig := fn.Type().(*types.Signature)
	i := argIndex(call, n.(ast.Expr))
	if i < 0 || i >= sig.Params().Len() || (sig.Variadic() && i >= sig.Params().Len()-1) {
		return false
	}
	m, ok := t.modes[sig.Params().At(i)]
	return ok && m != mOwned
}
