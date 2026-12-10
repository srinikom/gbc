// Package gbcvet checks gbc/!gbc twin pairs (docs/design/0040-go-source-mode.md
// decision 5, M48 T18): in each package directory, the files only gbc
// selects (//go:build gbc, GBC syntax) and the files only the go command
// selects (//go:build !gbc) must declare the same exported API: the same
// exported functions, methods, types, variables and constants, with the
// same signatures once GBC's modes are erased (ref[T], mut[T] and *T are
// all T; view[T] and mutview[T] are []T; lifetimes are dropped).
package gbcvet

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gbc/internal/gofiles"
)

// Finding is one API difference, at a declaration.
type Finding struct {
	Pos token.Position
	Msg string
}

func (f Finding) String() string { return fmt.Sprintf("%s: %s", f.Pos, f.Msg) }

// Vet checks the package directories named by args: a directory, or
// dir/... for it and every directory below (testdata, vendor and
// hidden directories skipped).
func Vet(args []string) ([]Finding, error) { return VetWith(args, nil) }

// SharedArcCheck checks the package in dir, whose Go files declare a
// type marked //gbc:shared arc (docs/design/0076-database-sql.md
// decision 8, M80 T3): the type is shareable through arc handles. gbc
// vet passes the translator's check (gbcvet cannot import it).
type SharedArcCheck func(dir string) ([]Finding, error)

// VetWith is Vet, also running arc over every directory whose Go files
// mark a type //gbc:shared arc.
func VetWith(args []string, arc SharedArcCheck) ([]Finding, error) {
	var dirs []string
	for _, a := range args {
		if strings.HasSuffix(a, "/...") || a == "..." {
			root := strings.TrimSuffix(strings.TrimSuffix(a, "..."), "/")
			if root == "" {
				root = "."
			}
			err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					n := d.Name()
					if p != root && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_")) {
						return filepath.SkipDir
					}
					dirs = append(dirs, p)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			continue
		}
		dirs = append(dirs, a)
	}
	var out []Finding
	for _, d := range dirs {
		fs, err := vetDir(d)
		if err != nil {
			return nil, err
		}
		out = append(out, fs...)
		if arc == nil {
			continue
		}
		marked, err := marksSharedArc(d)
		if err != nil {
			return nil, err
		}
		if marked {
			fs, err := arc(d)
			if err != nil {
				return nil, err
			}
			out = append(out, fs...)
		}
	}
	return out, nil
}

type decl struct {
	pos  token.Position
	kind string // func, type, var, const
	sig  string // modes erased
}

func vetDir(dir string) ([]Finding, error) {
	withTag, err := gofiles.List(dir, true)
	if err != nil {
		return nil, err
	}
	without, err := gofiles.List(dir, false)
	if err != nil {
		return nil, err
	}
	in := func(list []string, n string) bool {
		for _, m := range list {
			if m == n {
				return true
			}
		}
		return false
	}
	var gbcOnly, goOnly []string
	for _, n := range withTag {
		if !in(without, n) {
			gbcOnly = append(gbcOnly, n)
		}
	}
	for _, n := range without {
		if !in(withTag, n) {
			goOnly = append(goOnly, n)
		}
	}
	if len(gbcOnly) == 0 && len(goOnly) == 0 {
		return nil, nil
	}
	fset := token.NewFileSet()
	gbcAPI, err := api(fset, gbcOnly)
	if err != nil {
		return nil, err
	}
	goAPI, err := api(fset, goOnly)
	if err != nil {
		return nil, err
	}
	var out []Finding
	keys := map[string]bool{}
	for k := range gbcAPI {
		keys[k] = true
	}
	for k := range goAPI {
		keys[k] = true
	}
	var sorted []string
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		g, inGBC := gbcAPI[k]
		o, inGo := goAPI[k]
		switch {
		case !inGBC:
			out = append(out, Finding{o.pos, fmt.Sprintf("%s %s has no gbc twin (no //go:build gbc file of the package declares it)", o.kind, k)})
		case !inGo:
			out = append(out, Finding{g.pos, fmt.Sprintf("%s %s has no Go twin (no //go:build !gbc file of the package declares it)", g.kind, k)})
		case g.kind != o.kind || g.sig != o.sig:
			out = append(out, Finding{g.pos, fmt.Sprintf("%s %s differs from its Go twin at %s:%d with modes erased: %s here, %s there", g.kind, k, filepath.Base(o.pos.Filename), o.pos.Line, g.sig, o.sig)})
		}
	}
	return out, nil
}

// api collects the exported declarations of files.
func api(fset *token.FileSet, files []string) (map[string]decl, error) {
	out := map[string]decl{}
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				key := d.Name.Name
				if d.Recv != nil && len(d.Recv.List) == 1 {
					base := recvBase(d.Recv.List[0].Type)
					if !ast.IsExported(base) {
						continue
					}
					key = base + "." + key
				}
				if !ast.IsExported(d.Name.Name) {
					continue
				}
				out[key] = decl{fset.Position(d.Name.Pos()), "func", funcSig(d.Type)}
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					switch sp := sp.(type) {
					case *ast.TypeSpec:
						if ast.IsExported(sp.Name.Name) {
							out[sp.Name.Name] = decl{fset.Position(sp.Name.Pos()), "type", erase(sp.Type)}
						}
					case *ast.ValueSpec:
						kind := "var"
						if d.Tok == token.CONST {
							kind = "const"
						}
						for _, n := range sp.Names {
							if ast.IsExported(n.Name) {
								t := ""
								if sp.Type != nil {
									t = erase(sp.Type)
								}
								out[n.Name] = decl{fset.Position(n.Pos()), kind, t}
							}
						}
					}
				}
			}
		}
	}
	return out, nil
}

func recvBase(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return recvBase(x.X)
	case *ast.IndexExpr:
		if id, ok := x.X.(*ast.Ident); ok && modeWord[id.Name] {
			return recvBase(x.Index)
		}
		return recvBase(x.X)
	case *ast.IndexListExpr:
		if id, ok := x.X.(*ast.Ident); ok && modeWord[id.Name] {
			return recvBase(x.Indices[0])
		}
		return recvBase(x.X)
	case *ast.Ident:
		return x.Name
	}
	return ""
}

// modeWord: GBC wrappers that erase to their argument.
var modeWord = map[string]bool{"ref": true, "mut": true, "own": true}

func funcSig(ft *ast.FuncType) string {
	list := func(fl *ast.FieldList) string {
		if fl == nil {
			return ""
		}
		var ps []string
		for _, f := range fl.List {
			n := len(f.Names)
			if n == 0 {
				n = 1
			}
			for i := 0; i < n; i++ {
				ps = append(ps, erase(f.Type))
			}
		}
		return strings.Join(ps, ", ")
	}
	s := "func(" + list(ft.Params) + ")"
	if r := list(ft.Results); r != "" {
		s += " (" + r + ")"
	}
	return s
}

// erase renders a type with GBC's modes removed.
func erase(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return erase(x.X)
	case *ast.Ellipsis:
		return "..." + erase(x.Elt)
	case *ast.ArrayType:
		if x.Len == nil {
			return "[]" + erase(x.Elt)
		}
		return "[" + exprString(x.Len) + "]" + erase(x.Elt)
	case *ast.MapType:
		return "map[" + erase(x.Key) + "]" + erase(x.Value)
	case *ast.ChanType:
		return "chan " + erase(x.Value)
	case *ast.FuncType:
		return funcSig(x)
	case *ast.IndexExpr:
		return generic(x.X, []ast.Expr{x.Index})
	case *ast.IndexListExpr:
		return generic(x.X, x.Indices)
	case *ast.StructType:
		var fs []string
		for _, f := range x.Fields.List {
			var names []string
			for _, n := range f.Names {
				names = append(names, n.Name)
			}
			fs = append(fs, strings.Join(names, ", ")+" "+erase(f.Type))
		}
		return "struct{" + strings.Join(fs, "; ") + "}"
	}
	return exprString(e)
}

// generic: X[args] with GBC's wrappers erased and lifetime arguments
// dropped (view[byte, a] is []byte; Tok[a] is Tok).
func generic(x ast.Expr, args []ast.Expr) string {
	if id, ok := x.(*ast.Ident); ok {
		switch {
		case modeWord[id.Name]:
			return erase(args[0])
		case id.Name == "view" || id.Name == "mutview":
			return "[]" + erase(args[0])
		}
	}
	var keep []string
	for _, a := range args {
		if id, ok := a.(*ast.Ident); ok && len(id.Name) == 1 && id.Name >= "a" && id.Name <= "z" {
			continue // a lifetime argument
		}
		keep = append(keep, erase(a))
	}
	if len(keep) == 0 {
		return erase(x)
	}
	return erase(x) + "[" + strings.Join(keep, ", ") + "]"
}

func exprString(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprString(x.X) + "." + x.Sel.Name
	case *ast.BasicLit:
		return x.Value
	case *ast.InterfaceType:
		if len(x.Methods.List) == 0 {
			return "interface{}"
		}
		return "interface{...}"
	case *ast.ParenExpr:
		return exprString(x.X)
	}
	return fmt.Sprintf("%T", e)
}

// marksSharedArc reports whether a Go file of dir (the files the go
// command selects) has a //gbc:shared arc line.
func marksSharedArc(dir string) (bool, error) {
	files, err := gofiles.List(dir, false)
	if err != nil {
		return false, err
	}
	for _, n := range files {
		b, err := os.ReadFile(n)
		if err != nil {
			return false, err
		}
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) >= 2 && f[0] == "//gbc:shared" && f[1] == "arc" {
				return true, nil
			}
		}
	}
	return false, nil
}
