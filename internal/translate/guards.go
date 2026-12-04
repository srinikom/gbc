package translate

import (
	"go/ast"
	"go/types"
)

// //gbc:guards f... on a sync.Mutex (or RWMutex) field (M48 T11,
// docs/design/0040-go-source-mode.md decision 4) names the fields the
// mutex protects, instead of inferring them from what its lock regions
// write. The named fields move into mutex[SMuGuarded] (one struct per
// mutex, so a struct can have several), and every access to them must
// be inside a lock region of that mutex on the same value: an unlocked
// access is an error (review 2026-12-03), where an inferred mutex
// would lock implicitly. Re-locking is plain Lock, as in Go.

// planGuardsDirs records the fields each //gbc:guards names (before
// planMutexes, so an inferred mutex of the same struct skips them).
func (t *translator) planGuardsDirs() {
	t.guardsDir = map[*types.Var]*types.Var{}
	for i, d := range t.directives {
		if d.Name != "guards" {
			continue
		}
		fl, ok := d.Node.(*ast.Field)
		if !ok || len(fl.Names) != 1 {
			t.dirErrorf(d, "declare the mutex on its own line")
			continue
		}
		mu, _ := t.info.Defs[fl.Names[0]].(*types.Var)
		st := t.fieldStruct(mu)
		if mu == nil || st == nil {
			continue
		}
		for _, a := range d.Args {
			for j := 0; j < st.NumFields(); j++ {
				fv := st.Field(j)
				if fv.Name() != a {
					continue
				}
				if isSyncType(fv.Type(), "Mutex", "RWMutex") {
					t.dirErrorf(d, "%s is a mutex; a mutex guards data fields", a)
				} else if prev := t.guardsDir[fv]; prev != nil {
					t.dirErrorf(d, "%s is already guarded by %s", a, prev.Name())
				} else {
					t.guardsDir[fv] = mu
				}
			}
		}
		t.dirUsed[i] = true
	}
}

// fieldStruct: the struct type declaring field v.
func (t *translator) fieldStruct(v *types.Var) *types.Struct {
	if v == nil || !v.IsField() {
		return nil
	}
	var st *types.Struct
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if ts, ok := n.(*ast.TypeSpec); ok {
				if s, ok := t.info.Defs[ts.Name].Type().Underlying().(*types.Struct); ok {
					for i := 0; i < s.NumFields(); i++ {
						if s.Field(i) == v {
							st = s
						}
					}
				}
			}
			return st == nil
		})
	}
	return st
}

// guardsPlan fills p's guarded fields from its //gbc:guards (in struct
// order); false when p's mutex has none.
func (t *translator) guardsPlan(p *mutexPlan, st *types.Struct) bool {
	found := false
	for i := 0; i < st.NumFields(); i++ {
		if fv := st.Field(i); t.guardsDir[fv] == p.mu {
			p.guarded = append(p.guarded, fv)
			found = true
		}
	}
	if !found {
		return false
	}
	p.declared = true
	return true
}
