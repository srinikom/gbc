package translate

import (
	"go/ast"
	"go/types"
)

// Stateless library singletons (docs/design/0074-globals-written-after-
// start.md decision 5 (a)): a GBC global cannot move out of another
// package's global, and an owned interface value is not cloneable in
// general. A library global listed here holds a value without state
// (crypto/rand.Reader is &reader{}, an empty struct whose reads go to
// the OS), so Go code that copies it where an owned value is needed
// (var rander = rand.Reader, rander = rand.Reader, return rand.Reader)
// gets the library's constructor of an equivalent, independent value.
// Only identity comparison with the global differs (gbc build -explain,
// docs/limitations.md). TestFreshGlobalsStateless checks each entry's
// dynamic type is an empty struct in stdlib/gosrc.

// freshGlobals maps "path.Var" to the constructor that replaces a copy
// of it (called as pkg.Ctor() through the import's name).
var freshGlobals = map[string]string{
	"crypto/rand.Reader": "NewReader",
	"io.Discard":         "NewDiscard", // M99 T11
}

// genFreshGlobals rewrites owned uses of the listed globals in file f.
func (t *translator) genFreshGlobals(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		se, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		v, _ := t.info.Uses[se.Sel].(*types.Var)
		if v == nil || v.Pkg() == nil || t.local(v.Pkg()) {
			return true
		}
		ctor := freshGlobals[v.Pkg().Path()+"."+v.Name()]
		if ctor == "" || !t.freshContext(se) {
			return true
		}
		t.replaceNode(se, t.srcOf(se.X)+"."+ctor+"()")
		return false
	})
}

// freshContext: e is stored (assigned, a variable's initializer, a
// returned or sent value, a composite literal's element), or passed to
// a standard-library parameter that owns its argument (M99 T11:
// slog.NewTextHandler(io.Discard, nil)); not passed to another call,
// whose parameter may borrow it.
func (t *translator) freshContext(e ast.Expr) bool {
	if c, ok := t.parent[e].(*ast.CallExpr); ok {
		fn := t.calleeFunc(c)
		if fn == nil || fn.Pkg() == nil || t.local(fn.Pkg()) {
			return false
		}
		s := stdSigFor(qualifiedName(fn))
		for i, a := range c.Args {
			if a == e {
				return s != nil && i < len(s.params) && s.params[i] == mOwned && !fn.Type().(*types.Signature).Variadic()
			}
		}
		return false
	}
	return t.ownedContext(e)
}
