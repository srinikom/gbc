package translate

import (
	"go/ast"
	"go/parser"
	"sort"
	"testing"
)

// TestStdLockedFuncs: every lock-guarded closure field the translator
// rewrites (stdLockedFuncs) is declared mutex[*func(...)] by the
// library, with the parameter modes the table gives, and every such
// exported field of the library is in the table.
func TestStdLockedFuncs(t *testing.T) {
	sums := StdSummaries()
	found := map[string]bool{}
	var pkgs []string
	for p := range sums {
		pkgs = append(pkgs, p)
	}
	sort.Strings(pkgs)
	for _, p := range pkgs {
		for _, ty := range sums[p].Types {
			e, err := parser.ParseExpr(ty.Decl)
			if err != nil {
				continue // GBC-only forms go/parser does not read
			}
			st, ok := e.(*ast.StructType)
			if !ok {
				continue
			}
			for _, fl := range st.Fields.List {
				ix, ok := fl.Type.(*ast.IndexExpr)
				if !ok {
					continue
				}
				if id, ok := ix.X.(*ast.Ident); !ok || id.Name != "mutex" {
					continue
				}
				se, ok := ix.Index.(*ast.StarExpr)
				if !ok {
					continue
				}
				ft, ok := se.X.(*ast.FuncType)
				if !ok {
					continue
				}
				for _, n := range fl.Names {
					if !n.IsExported() {
						continue
					}
					key := p + "." + ty.Name + "." + n.Name
					found[key] = true
					want, ok := stdLockedFuncs[key]
					if !ok {
						t.Errorf("%s is mutex[*func(...)] in the library but not in stdLockedFuncs", key)
						continue
					}
					var got []mode
					for _, prm := range ft.Params.List {
						for range max(1, len(prm.Names)) {
							got = append(got, typeMode(prm.Type))
						}
					}
					for i, g := range got {
						w := mOwned
						if i < len(want) {
							w = want[i]
						}
						if g != w {
							t.Errorf("%s parameter %d: library mode %v, table %v", key, i, g, w)
						}
					}
				}
			}
		}
	}
	for key := range stdLockedFuncs {
		if !found[key] {
			t.Errorf("stdLockedFuncs lists %s, which the library does not declare mutex[*func(...)]", key)
		}
	}
}
