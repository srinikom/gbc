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
// //gbc:shared sync (T9) makes *T an arc[mutex[T]] instead, for values
// reaching goroutines: every statement that accesses the value takes
// one LockChecked guard per handle (rc.go), so a re-entrant access on
// one goroutine panics ("mutex already locked by this goroutine")
// instead of deadlocking.
func (t *translator) planShared() {
	t.syncTypes = map[*types.TypeName]bool{}
	t.sharedArc = map[*types.TypeName]int{}
	t.planArcTypes() // countingwg.go
	for i, d := range t.directives {
		if d.Name != "shared" {
			continue
		}
		ts, ok := d.Node.(*ast.TypeSpec)
		if !ok {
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
		if len(d.Args) > 0 && d.Args[0] == "arc" {
			t.planSharedArc(i, d, tn) // sharedarc.go
			continue
		}
		if t.arcTypes[tn] {
			t.dirErrorf(d, "%s has a sync.WaitGroup field, so it is shared through arc[%s] without a lock (Wait under a lock would block its goroutines' Done); remove the directive (docs/design/0060-shared-waitgroup.md)", tn.Name(), tn.Name())
			t.dirUsed[i] = true
			continue
		}
		t.rcTypes[tn] = true
		if len(d.Args) > 0 { // sync
			t.syncTypes[tn] = true
		}
		t.dirUsed[i] = true
	}
}
