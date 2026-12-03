package translate

import (
	"go/ast"
	"go/types"
)

// //gbc:shared on a type (docs/design/0040-go-source-mode.md decision 4,
// M48 T8): *T values are shared handles, rc[cell[T]], as with -rc but
// for the marked type only, from the start rather than when GBC reports
// an alias, and without the -rc warning (the source asks for it).
// Accesses take run-time borrows (rc.go), so a conflicting borrow is a
// panic at the Go line instead of a compile error: a class 2 difference.
// //gbc:shared sync (arc[mutex[T]], for values reaching goroutines) is
// T9.
func (t *translator) planShared() {
	for i, d := range t.directives {
		if d.Name != "shared" {
			continue
		}
		ts, ok := d.Node.(*ast.TypeSpec)
		if !ok {
			continue
		}
		if len(d.Args) > 0 {
			t.dirErrorf(d, "not implemented yet (M48 T9); use //gbc:shared without sync for values that stay on one goroutine")
			continue
		}
		tn, _ := t.info.Defs[ts.Name].(*types.TypeName)
		if tn == nil {
			continue
		}
		if _, isIface := tn.Type().Underlying().(*types.Interface); isIface {
			t.dirErrorf(d, "%s is an interface; mark the types that implement it", tn.Name())
			continue
		}
		t.rcTypes[tn] = true
		t.dirUsed[i] = true
	}
}
