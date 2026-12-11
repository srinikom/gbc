package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strconv"
	"strings"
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
	recvDeps := map[string][]string{}
	var hidden []FuncSummary // unexported methods (recvResult only)
	// the package's defined owning closure types (type HandlerFunc
	// *func(sync, ...)): a parameter of one owns its closure, as a
	// *func(...) parameter does
	ownTypes := map[string]bool{}
	for _, n := range names {
		f, err := parser.ParseFile(token.NewFileSet(), n, files[n], parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok {
				for _, sp := range gd.Specs {
					if ts, ok := sp.(*ast.TypeSpec); ok {
						if se, ok := ts.Type.(*ast.StarExpr); ok {
							if _, fn := se.X.(*ast.FuncType); fn {
								ownTypes[ts.Name.Name] = true
							}
						}
					}
				}
			}
		}
	}
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, files[n], parser.SkipObjectResolution|parser.ParseComments) // comments: //gbc:shared arc (sharedArcDoc)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					if d.Recv != nil {
						// an unexported method: only for the receiver
						// results of exported methods calling it
						// (math/big's return z.norm(), M73)
						key := funcKey(d)
						var h FuncSummary
						h.Key = key
						h.RecvResult, h.RecvBorrow, recvDeps[key] = gbcRecvResult(d)
						hidden = append(hidden, h)
					}
					continue
				}
				key := funcKey(d)
				fs := FuncSummary{Key: key, Sig: funcSig(d)}
				fs.Params, fs.Recv = declModes(d)
				i := 0
				for _, fl := range d.Type.Params.List {
					for range max(1, len(fl.Names)) {
						if id, ok := fl.Type.(*ast.Ident); ok && ownTypes[id.Name] && i < len(fs.Params) {
							fs.Params[i] = "ownfunc"
						}
						i++
					}
				}
				fs.Unsupported = unsupportedDoc(d)
				var rdeps []string
				fs.RecvResult, fs.RecvBorrow, rdeps = gbcRecvResult(d)
				recvDeps[key] = rdeps
				if i, dup := at[key]; dup {
					s.Funcs[i] = fs // the last declaration wins, as stdsig did
					continue
				}
				at[key] = len(s.Funcs)
				s.Funcs = append(s.Funcs, fs)
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					if ts, ok := sp.(*ast.TypeSpec); ok && ts.Name.IsExported() {
						tsum := TypeSummary{Name: ts.Name.Name, Decl: types.ExprString(ts.Type)}
						if sharedArcDoc(d, ts) {
							tsum.Shared = "arc"
						}
						s.Types = append(s.Types, tsum)
						if it, ok := ts.Type.(*ast.InterfaceType); ok {
							s.Funcs = append(s.Funcs, ifaceMethodSummaries(ts.Name.Name, it)...)
						}
					}
				}
			}
		}
	}
	all := append(slices.Clone(s.Funcs), hidden...)
	resolveRecvResults(all, recvDeps)
	for i := range s.Funcs {
		s.Funcs[i].RecvResult = all[i].RecvResult
	}
	s.Encode() // sorts and hashes; JSON encoding of these fields cannot fail
	return s
}

// declModes reads the parameter and receiver modes of a GBC declaration.
func declModes(fd *ast.FuncDecl) (params []string, recv string) {
	for _, fl := range fd.Type.Params.List {
		m := pinName(typeMode(fl.Type))
		if il, ok := fl.Type.(*ast.IndexListExpr); ok && len(il.Indices) == 2 {
			if id, ok := il.Indices[1].(*ast.Ident); ok && id.Name == "nil" && (m == "ref" || m == "mut") {
				m += "nil" // ref[T, nil], mut[T, nil] (0058; M82 T5)
			}
		}
		if el, ok := fl.Type.(*ast.Ellipsis); ok && typeMode(el.Elt) == mMut {
			m = "mutlist" // ...mut[any]: a list of exclusive borrows (0076 decision 1 (A))
		}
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

// ifaceMethodSummaries: the methods an exported GBC interface declares,
// keyed "I.M", with their parameter modes and the receiver mode: mut
// for a method declared with the mut marker (Close(mut) error), else
// ref (calls through an interface borrow it).
func ifaceMethodSummaries(name string, it *ast.InterfaceType) []FuncSummary {
	var out []FuncSummary
	for _, f := range it.Methods.List {
		ft, ok := f.Type.(*ast.FuncType)
		if !ok || len(f.Names) == 0 {
			continue // an embedded interface: its own methods
		}
		params := ft.Params.List
		recv := "ref"
		if len(params) > 0 && len(params[0].Names) <= 1 {
			if id, ok := params[0].Type.(*ast.Ident); ok && id.Name == "mut" {
				recv, params = "mut", params[1:] // Close(mut), Log(_ mut, args ...any)
			}
		} else if len(params) > 0 && params[0].Names[0].Name == "mut" {
			// Exec(mut, ctx C, q string): Go's parser groups the
			// marker with the first parameter's name (M80 T4)
			first := *params[0]
			first.Names = first.Names[1:]
			recv, params = "mut", append([]*ast.Field{&first}, params[1:]...)
		}
		fd := &ast.FuncDecl{Name: f.Names[0], Type: &ast.FuncType{Params: &ast.FieldList{List: params}, Results: ft.Results}}
		ps, _ := declModes(fd)
		for _, n := range f.Names {
			if n.IsExported() {
				out = append(out, FuncSummary{Key: name + "." + n.Name, Sig: n.Name + types.ExprString(fd.Type)[len("func"):], Params: ps, Recv: recv})
			}
		}
	}
	return out
}

// gbcRecvResult reads from a GBC method declaration whether its first
// result borrows its reference receiver (a ref[T] or mut[T] result of a
// ref[T] or mut[T] receiver: recvBorrow) and whether every return
// returns the receiver itself or a call on it of a method listed in
// deps (recvResult, provided every method in deps is receiver-returning
// too: resolveRecvResults) (0070 decision 2).
func gbcRecvResult(fd *ast.FuncDecl) (recvResult, recvBorrow bool, deps []string) {
	if fd.Recv == nil || len(fd.Recv.List) != 1 || len(fd.Recv.List[0].Names) != 1 || fd.Type.Results == nil || fd.Body == nil {
		return false, false, nil
	}
	if m := typeMode(fd.Recv.List[0].Type); m != mRef && m != mMut {
		return false, false, nil
	}
	rs := fd.Type.Results.List
	if len(rs) == 0 {
		return false, false, nil
	}
	if m := typeMode(rs[0].Type); m != mRef && m != mMut || baseTypeName(rs[0].Type) != baseTypeName(fd.Recv.List[0].Type) {
		return false, false, nil // a borrow of another type (an Unwrap)
	}
	if len(rs) != 1 || len(rs[0].Names) > 1 {
		return false, true, nil
	}
	z := fd.Recv.List[0].Names[0].Name
	ok := true
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				if id, isID := l.(*ast.Ident); isID && id.Name == z {
					ok = false
				}
			}
		case *ast.ReturnStmt:
			if len(n.Results) != 1 {
				ok = false
				break
			}
			ms, isRecv := gbcRecvCalls(n.Results[0], z)
			if !isRecv {
				ok = false
			}
			deps = append(deps, ms...)
		}
		return ok
	})
	if !ok {
		return false, true, nil
	}
	return true, true, deps
}

// gbcRecvCalls: e is z, or a chain of method calls on z; it returns
// the methods called.
func gbcRecvCalls(e ast.Expr, z string) ([]string, bool) {
	var ms []string
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.Ident:
			return ms, x.Name == z
		case *ast.CallExpr:
			if se, ok := x.Fun.(*ast.SelectorExpr); ok {
				ms = append(ms, se.Sel.Name)
				e = se.X
				continue
			}
		}
		return nil, false
	}
}

// resolveRecvResults clears RecvResult of methods whose returns call a
// method of the same type that is not receiver-returning (a greatest
// fixed point over the package).
func resolveRecvResults(funcs []FuncSummary, deps map[string][]string) {
	at := map[string]int{}
	for i, f := range funcs {
		at[f.Key] = i
	}
	for changed := true; changed; {
		changed = false
		for i := range funcs {
			f := &funcs[i]
			if !f.RecvResult {
				continue
			}
			typ, _, _ := strings.Cut(f.Key, ".")
			for _, m := range deps[f.Key] {
				j, ok := at[typ+"."+m]
				if !ok || !funcs[j].RecvResult {
					f.RecvResult = false
					changed = true
					break
				}
			}
		}
	}
}

// sharedArcDoc reports whether a GBC library type declaration carries
// //gbc:shared arc (0076 decision 8): its doc comment, or the GenDecl's
// for a single spec.
func sharedArcDoc(gd *ast.GenDecl, ts *ast.TypeSpec) bool {
	docs := []*ast.CommentGroup{ts.Doc}
	if len(gd.Specs) == 1 {
		docs = append(docs, gd.Doc)
	}
	for _, cg := range docs {
		if cg == nil {
			continue
		}
		for _, c := range cg.List {
			if f := strings.Fields(c.Text); len(f) >= 2 && f[0] == "//gbc:shared" && f[1] == "arc" {
				return true
			}
		}
	}
	return false
}

// unsupportedDoc is the reason of a //gbc:unsupported "reason" line in
// fd's doc comment, or "".
func unsupportedDoc(fd *ast.FuncDecl) string {
	if fd.Doc == nil {
		return ""
	}
	for _, c := range fd.Doc.List {
		if rest, ok := strings.CutPrefix(c.Text, "//gbc:unsupported "); ok {
			if r, err := strconv.Unquote(strings.TrimSpace(rest)); err == nil {
				return r
			}
		}
	}
	return ""
}
