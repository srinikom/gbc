package translate

import (
	"fmt"
	"gbc/internal/directive"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"

	"gbc/internal/gofiles"
)

// Twins (docs/design/0040-go-source-mode.md decision 5, M47 T5): a
// gbc-tagged file in GBC syntax replaces its !gbc Go twin for GBC. Go
// call sites are lowered for the signatures the translator infers from
// the Go twin, so the GBC twin must declare those same modes. A function
// whose GBC declaration differs is reported at its Go declaration with
// both signatures (decision recorded 2026-12-02), instead of as type
// errors at every call site.

// twinMismatches compares every function declared in a gbc-only file of
// a translated package with the lowered declaration of the same function
// (same receiver type and name) and reports those that differ.
func (t *translator) twinMismatches(outs []*rendered) []gbcDiag {
	if len(t.roots) > 0 && strings.HasPrefix(t.roots[0], virtualRoot) {
		return nil // in-memory sources: no directory to read twins from
	}
	var out []gbcDiag
	for pi := range t.srcPkgs {
		var idx []int
		for i := range t.names {
			if t.pkgOfFile[i] == pi {
				idx = append(idx, i)
			}
		}
		if len(idx) == 0 {
			continue
		}
		gbcFiles := gbcOnlyFiles(filepath.Dir(t.names[idx[0]]))
		if len(gbcFiles) == 0 {
			continue
		}
		// lowered declarations of the package, by receiver type and name
		type lowDecl struct {
			file, off int
			sig       string
			types     string
		}
		lowered := map[string]lowDecl{}
		for _, i := range idx {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "", outs[i].text.String(), parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok {
					lowered[funcKey(fd)] = lowDecl{file: i, off: fset.Position(fd.Name.Pos()).Offset, sig: funcSig(fd), types: funcTypes(fd)}
				}
			}
		}
		for _, name := range gbcFiles {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
			if err != nil {
				continue // GBC reports it when it checks the package
			}
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok {
					continue
				}
				low, ok := lowered[funcKey(fd)]
				if !ok || low.types == funcTypes(fd) {
					continue
				}
				p := fset.Position(fd.Name.Pos())
				out = append(out, gbcDiag{file: low.file, off: low.off, cat: "translate", msg: fmt.Sprintf(
					"the gbc twin %s:%d declares %s, but this function lowers to %s; Go call sites are lowered for the latter, so declare the same modes in the gbc file",
					filepath.Base(name), p.Line, funcSig(fd), low.sig)})
			}
		}
	}
	return out
}

// gbcOnlyFiles lists the files of dir that only GBC selects (the gbc
// tag): its gbc-tagged files.
func gbcOnlyFiles(dir string) []string {
	withTag, err := gofiles.List(dir, true)
	if err != nil {
		return nil
	}
	without, _ := gofiles.List(dir, false)
	goSel := map[string]bool{}
	for _, n := range without {
		goSel[n] = true
	}
	var out []string
	for _, n := range withTag {
		if !goSel[n] {
			out = append(out, n)
		}
	}
	return out
}

// funcKey is "Recv.Name" (the receiver's base type, modes and pointers
// stripped) or "Name".
func funcKey(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	e := fd.Recv.List[0].Type
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
			continue
		case *ast.IndexExpr:
			if id, ok := x.X.(*ast.Ident); ok && (id.Name == "ref" || id.Name == "mut") {
				e = x.Index
				continue
			}
			e = x.X // a generic receiver T[P]
			continue
		case *ast.IndexListExpr:
			if id, ok := x.X.(*ast.Ident); ok && (id.Name == "ref" || id.Name == "mut") {
				e = x.Indices[0] // ref[T, nil]: a nil-able receiver (M87)
				continue
			}
			e = x.X
			continue
		}
		break
	}
	return types.ExprString(e) + "." + fd.Name.Name
}

// funcTypes is the receiver, parameter and result types of fd, one per
// declared name, without names: what must agree between twins.
func funcTypes(fd *ast.FuncDecl) string {
	var b strings.Builder
	list := func(fl *ast.FieldList) {
		b.WriteString("(")
		if fl != nil {
			for _, f := range fl.List {
				n := len(f.Names)
				if n == 0 {
					n = 1
				}
				for k := 0; k < n; k++ {
					b.WriteString(types.ExprString(f.Type) + ",")
				}
			}
		}
		b.WriteString(")")
	}
	list(fd.Recv)
	list(fd.Type.Params)
	list(fd.Type.Results)
	return b.String()
}

// funcSig renders fd's signature as written: "(c mut[Counter]) Add(s
// ref[string])".
func funcSig(fd *ast.FuncDecl) string {
	list := func(fl *ast.FieldList) string {
		var parts []string
		if fl != nil {
			for _, f := range fl.List {
				var names []string
				for _, n := range f.Names {
					names = append(names, n.Name)
				}
				s := types.ExprString(f.Type)
				if len(names) > 0 {
					s = strings.Join(names, ", ") + " " + s
				}
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	}
	s := fd.Name.Name + "(" + list(fd.Type.Params) + ")"
	if fd.Recv != nil {
		s = "(" + list(fd.Recv) + ") " + s
	}
	if r := fd.Type.Results; r != nil && len(r.List) > 0 {
		if len(r.List) == 1 && len(r.List[0].Names) == 0 {
			s += " " + list(r)
		} else {
			s += " (" + list(r) + ")"
		}
	}
	return s
}

// inputs lists the files and directories the translation depends on
// (Result.Inputs, Result.Dirs).
func (t *translator) inputs() (files, dirs []string) {
	if len(t.roots) > 0 && strings.HasPrefix(t.roots[0], virtualRoot) {
		return nil, nil
	}
	seenF, seenD := map[string]bool{}, map[string]bool{}
	addF := func(p string) {
		if abs, err := filepath.Abs(p); err == nil && !seenF[abs] {
			seenF[abs] = true
			files = append(files, abs)
		}
	}
	for _, n := range t.names {
		addF(n)
		if abs, err := filepath.Abs(filepath.Dir(n)); err == nil && !seenD[abs] {
			seenD[abs] = true
			dirs = append(dirs, abs)
			for _, g := range gbcOnlyFiles(abs) {
				addF(g)
			}
		}
	}
	if t.mod.root != "" {
		addF(filepath.Join(t.mod.root, "go.mod"))
		// gbc.hints (M50 T6): recorded even when missing, so creating it
		// invalidates the lowering cache (a missing input hashes as empty)
		addF(filepath.Join(t.mod.root, directive.HintsFile))
	}
	sort.Strings(files)
	sort.Strings(dirs)
	return files, dirs
}
