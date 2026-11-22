package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"sync"

	"gbc/stdlib"
)

// mode is how a parameter (or receiver) receives its argument in GBC.
type mode int

const (
	mOwned   mode = iota // moved (or copied when Copy)
	mRef                 // ref[T]
	mMut                 // mut[T]
	mView                // view[E] for a Go []E
	mMutView             // mutview[E]
	mRefBox              // ref[*T]: a borrow of a nil-able box
	mMutBox              // mut[*T]
)

func (m mode) borrowed() bool { return m != mOwned }

// stdSig is the GBC signature of a standard-library function or method:
// the mode of each parameter (and of the receiver).
type stdSig struct {
	params []mode
	recv   mode
	ownFn  []bool // the parameter is an owning closure *func(...) (0004)
}

var (
	stdOnce sync.Once
	stdSigs map[string]*stdSig // "strings.Index", "bufio.Scanner.Text"
	stdPkgs = []string{"math", "strconv", "strings", "unicode", "unicode/utf8", "io", "os", "bufio", "time", "context", "slices", "sort", "maps"}
)

// loadStdSigs reads the GBC signatures of the embedded standard library
// (docs/design/0014-stdlib.md, 0015), so the translator always agrees
// with the library it targets.
func loadStdSigs() map[string]*stdSig {
	stdOnce.Do(func() {
		stdSigs = map[string]*stdSig{}
		fset := token.NewFileSet()
		for _, path := range stdPkgs {
			files := stdlib.Files(path)
			names := make([]string, 0, len(files))
			for n := range files {
				names = append(names, n)
			}
			sort.Strings(names)
			pkg := path // keys by import path (0031 decision 7)
			for _, n := range names {
				f, err := parser.ParseFile(fset, n, files[n], 0)
				if err != nil {
					continue
				}
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok || !fd.Name.IsExported() {
						continue
					}
					s := &stdSig{}
					for _, fl := range fd.Type.Params.List {
						m := typeMode(fl.Type)
						se, own := fl.Type.(*ast.StarExpr)
						if own {
							_, own = se.X.(*ast.FuncType)
						}
						for range max(1, len(fl.Names)) {
							s.params = append(s.params, m)
							s.ownFn = append(s.ownFn, own)
						}
					}
					key := pkg + "." + fd.Name.Name
					if fd.Recv != nil && len(fd.Recv.List) == 1 {
						rt := fd.Recv.List[0].Type
						s.recv = typeMode(rt)
						key = pkg + "." + baseTypeName(rt) + "." + fd.Name.Name
					}
					stdSigs[key] = s
				}
			}
		}
	})
	return stdSigs
}

// typeMode classifies a GBC parameter type expression.
func typeMode(t ast.Expr) mode {
	var x ast.Expr
	switch t := t.(type) {
	case *ast.IndexExpr:
		x = t.X
	case *ast.IndexListExpr:
		x = t.X
	default:
		return mOwned
	}
	id, ok := x.(*ast.Ident)
	if !ok {
		return mOwned
	}
	switch id.Name {
	case "ref":
		return mRef
	case "mut":
		return mMut
	case "view":
		return mView
	case "mutview":
		return mMutView
	}
	return mOwned
}

// baseTypeName returns T for receivers T, *T, ref[T], mut[T[a]].
func baseTypeName(t ast.Expr) string {
	for {
		switch x := t.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			if id, ok := x.X.(*ast.Ident); ok && (id.Name == "ref" || id.Name == "mut") {
				t = x.Index
			} else {
				t = x.X
			}
		case *ast.IndexListExpr:
			if id, ok := x.X.(*ast.Ident); ok && (id.Name == "ref" || id.Name == "mut") {
				t = x.Indices[0]
			} else {
				t = x.X
			}
		default:
			return ""
		}
	}
}

// builtinSig gives the GBC argument modes of the compiler-provided
// functions (the generic built-ins of slices and sort, errors) for a call
// with nargs arguments;
// elemCopy reports whether the slice element type is Copy (a value
// argument is then passed by value, otherwise borrowed).
func builtinSig(name string, nargs int, elemCopy bool) []mode {
	val := mOwned
	if !elemCopy {
		val = mRef
	}
	switch name {
	case "sort.SliceStable", "slices.SortStableFunc":
		return pad([]mode{mMutView}, nargs)
	case "slices.ContainsFunc", "slices.IndexFunc", "slices.Max", "slices.Min":
		return pad([]mode{mView}, nargs)
	case "slices.BinarySearch", "slices.Contains", "slices.Index":
		return []mode{mView, val}
	case "errors.Is":
		return []mode{mRef, mRef}
	case "errors.Unwrap":
		return []mode{mRef}
	case "errors.As":
		return []mode{mRef, mOwned} // rewritten to errors.As[T](&err) (errwrap.go)
	case "errors.AsType":
		return []mode{mRef} // errors.AsType[*T](err) -> errors.AsType[T](&err) (errwrap.go)
	}
	return nil
}

func pad(ms []mode, n int) []mode {
	for len(ms) < n {
		ms = append(ms, mOwned)
	}
	return ms
}
