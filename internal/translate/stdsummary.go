package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sort"
	"sync"

	"gbc/stdlib"
)

// Standard-library summaries (M49 T7): GBC's standard library is written
// in GBC, so its packages' summaries are read from their sources (the
// embedded stdlib), not inferred. stdsig.go's table of call modes is
// built from them, so the translator, a module's summaries and the
// library agree on one format.

var (
	stdSumOnce sync.Once
	stdSums    map[string]*Summary
)

// StdSummaries returns the summaries of the standard-library packages
// the translator lowers calls into, by import path.
func StdSummaries() map[string]*Summary {
	stdSumOnce.Do(func() {
		stdSums = map[string]*Summary{}
		for _, path := range stdPkgs {
			stdSums[path] = stdSummary(path)
		}
	})
	return stdSums
}

// stdSummary builds the summary of standard-library package path from
// its GBC sources: every exported function and method (methods of
// unexported types too: values of them are returned), with its GBC
// signature and parameter modes, and the exported types.
func stdSummary(path string) *Summary {
	s := &Summary{Version: SummaryVersion, Package: path}
	files := stdlib.Files(path)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	fset := token.NewFileSet()
	at := map[string]int{}
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, files[n], parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				key := funcKey(d)
				fs := FuncSummary{Key: key, Sig: funcSig(d)}
				fs.Params, fs.Recv = declModes(d)
				if i, dup := at[key]; dup {
					s.Funcs[i] = fs // the last declaration wins, as stdsig did
					continue
				}
				at[key] = len(s.Funcs)
				s.Funcs = append(s.Funcs, fs)
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					if ts, ok := sp.(*ast.TypeSpec); ok && ts.Name.IsExported() {
						s.Types = append(s.Types, TypeSummary{Name: ts.Name.Name, Decl: types.ExprString(ts.Type)})
					}
				}
			}
		}
	}
	s.Encode() // sorts and hashes; JSON encoding of these fields cannot fail
	return s
}

// declModes reads the parameter and receiver modes of a GBC declaration.
func declModes(fd *ast.FuncDecl) (params []string, recv string) {
	for _, fl := range fd.Type.Params.List {
		m := pinName(typeMode(fl.Type))
		if se, ok := fl.Type.(*ast.StarExpr); ok {
			if _, fn := se.X.(*ast.FuncType); fn {
				m = "ownfunc"
			}
		}
		for range max(1, len(fl.Names)) {
			params = append(params, m)
		}
	}
	if fd.Recv != nil && len(fd.Recv.List) == 1 {
		recv = pinName(typeMode(fd.Recv.List[0].Type))
	}
	return params, recv
}
