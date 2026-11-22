package translate

import (
	"go/ast"
	"go/constant"
	"go/types"
	"sort"
	"strings"
)

// Printing interface values (M37). A GBC interface value always owns a
// box, and fmt prints a struct, array, slice or map inside an interface
// as &{...}, like the *T Go usually stores (0005). When the Go program
// stores such a value by value (geometry(rect{3, 4}), which the
// translator boxes), Go prints {3 4}. The translator knows which types the
// program stores by value, so it prints those through a generated helper
// that asserts the dynamic type, which gives a ref[T] that fmt prints
// like Go's value:
//
//	func _show_geometry(g ref[geometry]) string {
//		switch v := g.(type) {
//		case rect:
//			return fmt.Sprint(v)
//		}
//		return fmt.Sprint(g)
//	}
//
// The helper returns a string, which prints the same as the value only
// for the Println family and a plain %v, so other uses are rejected, as
// are the cases where GBC cannot tell what Go would print: a type stored
// both as T and as *T (GBC's assertion matches both), interface values
// nested in a printed composite, unnamed types, and a String or Error
// method that Go's method-set rule ignores for a stored value but GBC
// calls.

// showArg is a printed argument rewritten to a _show helper call.
type showArg struct {
	iface types.Type   // the argument's interface type
	cases []types.Type // the stored-by-value types it may hold
	fmtID string       // the file's name for package fmt
}

// planIfacePrint finds the printed interface arguments; it reports the
// ones it cannot print exactly.
func (t *translator) planIfacePrint() {
	t.showArgs = map[ast.Expr]*showArg{}
	var byValue, byPtr []types.Type
	has := func(ts []types.Type, ty types.Type) bool {
		for _, x := range ts {
			if types.Identical(x, ty) {
				return true
			}
		}
		return false
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			tv, ok := t.info.Types[e]
			if !ok || tv.IsType() || tv.Type == nil || tv.IsNil() || isIfaceType(tv.Type) {
				return true
			}
			if t.ifaceTarget(e) == nil {
				return true
			}
			if p, ok := tv.Type.Underlying().(*types.Pointer); ok {
				if !has(byPtr, p.Elem()) {
					byPtr = append(byPtr, p.Elem())
				}
			} else if boxedComposite(tv.Type) && !has(byValue, tv.Type) {
				byValue = append(byValue, tv.Type)
			}
			return true
		})
	}
	if len(byValue) == 0 {
		return
	}
	// stored is the stored-by-value types an interface type may hold.
	stored := func(iface types.Type) []types.Type {
		it := iface.Underlying().(*types.Interface)
		var out []types.Type
		for _, ty := range byValue {
			if types.Implements(ty, it) {
				out = append(out, ty)
			}
		}
		return out
	}
	var nested func(ty types.Type, seen map[types.Type]bool) bool
	nested = func(ty types.Type, seen map[types.Type]bool) bool {
		if seen[ty] {
			return false
		}
		seen[ty] = true
		if isIfaceType(ty) {
			return len(stored(ty)) > 0
		}
		switch u := ty.Underlying().(type) {
		case *types.Pointer:
			return nested(u.Elem(), seen)
		case *types.Slice:
			return nested(u.Elem(), seen)
		case *types.Array:
			return nested(u.Elem(), seen)
		case *types.Map:
			return nested(u.Key(), seen) || nested(u.Elem(), seen)
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				if nested(u.Field(i).Type(), seen) {
					return true
				}
			}
		}
		return false
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn := t.calleeFunc(call) // fmt.F, or an alias of it (funcaliases.go)
			if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" {
				return true
			}
			var pkgID *ast.Ident
			fun := call.Fun
			if val := t.aliasOf(fun); val != nil {
				fun = val
			}
			if sel, ok := unparen(fun).(*ast.SelectorExpr); ok {
				pkgID, _ = sel.X.(*ast.Ident)
			}
			first, format := 0, -1
			switch fn.Name() {
			case "Println", "Sprintln":
			case "Fprintln":
				first = 1
			case "Print", "Sprint":
			case "Fprint":
				first = 1
			case "Printf", "Sprintf", "Errorf":
				first, format = 1, 0
			case "Fprintf":
				first, format = 2, 1
			default:
				return true
			}
			var verbs []string
			if format >= 0 && format < len(call.Args) {
				if tv := t.info.Types[call.Args[format]]; tv.Value != nil && tv.Value.Kind() == constant.String {
					verbs = printfVerbs(constant.StringVal(tv.Value))
				}
			}
			for i := first; i < len(call.Args); i++ {
				a := call.Args[i]
				ty := t.typeOf(a)
				if ty == nil {
					continue
				}
				if _, tp := ty.(*types.TypeParam); tp {
					continue
				}
				if !isIfaceType(ty) {
					if nested(ty, map[types.Type]bool{}) {
						t.errorf(a.Pos(), "printing an interface value inside a %s is not supported (GBC prints the struct values it holds as &{...})", t.gbcType(ty))
					}
					continue
				}
				cases := stored(ty)
				if len(cases) == 0 {
					continue
				}
				switch {
				case format < 0 && !strings.HasSuffix(fn.Name(), "ln"):
					t.errorf(a.Pos(), "printing an interface value holding a struct with fmt.%s is not supported (GBC prints it as &{...}; use fmt.%sln or %%v)", fn.Name(), fn.Name())
					continue
				case format >= 0 && (verbs == nil || i-first >= len(verbs) || verbs[i-first] != "v"):
					t.errorf(a.Pos(), "printing an interface value holding a struct with a verb other than %%v is not supported (GBC prints it as &{...})")
					continue
				}
				if why := showProblem(cases, byPtr, has); why != "" {
					t.errorf(a.Pos(), "printing this interface value is not supported: %s", why)
					continue
				}
				if pkgID == nil {
					continue
				}
				t.showArgs[a] = &showArg{iface: ty, cases: cases, fmtID: pkgID.Name}
			}
			return true
		})
	}
}

// showProblem explains why GBC cannot print values of the stored types
// like Go, or returns "".
func showProblem(cases, byPtr []types.Type, has func([]types.Type, types.Type) bool) string {
	for _, ty := range cases {
		if _, named := ty.(*types.Named); !named {
			return "it may hold a value of an unnamed type"
		}
		if has(byPtr, ty) {
			return "the program stores both " + ty.String() + " and *" + ty.String() + " values in interfaces (GBC cannot tell them apart)"
		}
		vm := types.NewMethodSet(ty)
		pm := types.NewMethodSet(types.NewPointer(ty))
		for _, name := range []string{"Error", "String"} {
			if vm.Lookup(nil, name) == nil && pm.Lookup(nil, name) == nil {
				continue
			}
			if vm.Lookup(nil, name) == nil {
				return ty.String() + " has a pointer-receiver " + name + " method, which Go does not call on the stored value but GBC does"
			}
		}
	}
	return ""
}

// boxedComposite: a type whose values GBC prints as &{...} inside an
// interface (0005).
func boxedComposite(ty types.Type) bool {
	switch ty.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map:
		return true
	}
	return false
}

// printfVerbs returns the verb (flags, width and precision included, e.g.
// "v", "+v", "8.2f") consuming each argument of a constant format, or nil
// when it uses explicit argument indexes.
func printfVerbs(format string) []string {
	var out []string
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		if i < len(format) && format[i] == '%' {
			continue
		}
		start := i
		for i < len(format) && strings.IndexByte("+-# 0123456789.*[]", format[i]) >= 0 {
			if format[i] == '[' {
				return nil
			}
			if format[i] == '*' {
				out = append(out, "*")
			}
			i++
		}
		if i < len(format) {
			out = append(out, format[start:i+1])
		}
	}
	return out
}

// genIfacePrint rewrites the planned arguments in one file.
func (t *translator) genIfacePrint(f *ast.File) {
	if len(t.showArgs) == 0 {
		return
	}
	ast.Inspect(f, func(n ast.Node) bool {
		a, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		s := t.showArgs[a]
		if s == nil {
			return true
		}
		name := t.showHelper(s)
		pre := name + "(&"
		if _, b := t.borrowMode(t.varOf(unparen(a))); b {
			pre = name + "(" // already a ref[I] / mut[I]
		}
		t.wrapNode(a, pre, ")", lvAdapt)
		return true
	})
}

// showHelper returns the name of the _show helper for s, generating it.
func (t *translator) showHelper(s *showArg) string {
	it := t.gbcType(s.iface)
	var b strings.Builder
	for _, r := range it {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	var cases []string
	for _, ty := range s.cases {
		cases = append(cases, t.gbcType(ty))
	}
	sort.Strings(cases)
	name := "_show_" + b.String() // the stored types depend only on the interface
	var body strings.Builder
	body.WriteString("func " + name + "(x ref[" + it + "]) string {\n\tswitch v := x.(type) {\n")
	for _, c := range cases {
		body.WriteString("\tcase " + c + ":\n\t\treturn " + s.fmtID + ".Sprint(v)\n")
	}
	body.WriteString("\t}\n\treturn " + s.fmtID + ".Sprint(x)\n}\n")
	t.addHelper(name, body.String())
	return name
}
