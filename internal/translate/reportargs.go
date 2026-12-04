package translate

import (
	"go/ast"
	"go/types"
	"strconv"
)

// Reporting arguments (M52 T13): testing's reporting methods only format
// their ...any arguments. A slice, map, array or struct argument would
// have to be boxed into the any, and GBC's fmt prints a box as a pointer
// (&[1 2]), so the call formats at the call site instead, where fmt knows
// the static types:
//
//	t.Log(xs, p)        -> t.Logf(&"%s", fmt.Sprintln(xs, p))
//	t.Errorf(f, xs, p)  -> t.Errorf(&"%s", fmt.Sprintf(f, xs, p))
//
// Log, Error, Fatal and Skip become their f forms over fmt.Sprintln
// (Go formats them as Sprintln; the testing package drops one trailing
// newline). The arguments are borrowed by fmt, not moved or copied.
// Calls whose arguments are all basic, pointers or interfaces are left
// as they are.

// reportingMethods maps testing's reporting methods to their f forms.
var reportingMethods = map[string]string{
	"Log": "Logf", "Logf": "Logf", "Error": "Errorf", "Errorf": "Errorf",
	"Fatal": "Fatalf", "Fatalf": "Fatalf", "Skip": "Skipf", "Skipf": "Skipf",
}

func (t *translator) genReportArgs(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 || call.Ellipsis.IsValid() {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		fn := t.calleeFunc(call)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" {
			return true
		}
		fform, ok := reportingMethods[fn.Name()]
		if !ok {
			return true
		}
		sig, ok := fn.Type().(*types.Signature)
		if !ok || sig.Recv() == nil || !sig.Variadic() {
			return true
		}
		first := sig.Params().Len() - 1 // the first ...any argument
		boxed := false
		for _, a := range call.Args[min(first, len(call.Args)):] {
			if needsBox(t.typeOf(a)) {
				boxed = true
			}
		}
		if !boxed {
			return true
		}
		pkg := fmtName(f)
		if pkg == "" {
			return true // fmt imported as _ or .: left as is
		}
		if pkg == "fmt" {
			t.ensureImport(f, "fmt")
		}
		format := pkg + ".Sprintln("
		if fform == fn.Name() {
			format = pkg + ".Sprintf("
		}
		if fform != fn.Name() {
			t.replaceNode(sel.Sel, fform)
		}
		t.edFor(call).wrap(t.off(call.Args[0].Pos()), t.off(call.Args[len(call.Args)-1].End()), "&"+strconv.Quote("%s")+", "+format, ")", lvClone+2)
		return true
	})
}

// needsBox reports whether a value of type ty passed as an any would be
// boxed by the translator (genBoxing): not a basic type, pointer,
// interface or nil.
func needsBox(ty types.Type) bool {
	if ty == nil || isIfaceType(ty) {
		return false
	}
	if _, ok := ty.(*types.Pointer); ok {
		return false
	}
	if b, ok := ty.Underlying().(*types.Basic); ok && (b.Kind() == types.UntypedNil || b.Info()&(types.IsBoolean|types.IsNumeric|types.IsString) != 0) {
		return false
	}
	switch ty.Underlying().(type) {
	case *types.Slice, *types.Map, *types.Array, *types.Struct:
		return true
	}
	return false
}

// fmtName returns the name under which file f refers to package fmt:
// "fmt" when it is not imported (it will be), its alias when it is
// imported under one, "" when it is imported as _ or ..
func fmtName(f *ast.File) string {
	for _, imp := range f.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path == "fmt" {
			if imp.Name == nil {
				return "fmt"
			}
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				return ""
			}
			return imp.Name.Name
		}
	}
	return "fmt"
}
