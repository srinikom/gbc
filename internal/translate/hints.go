package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"

	"gbc/internal/directive"
	"gbc/internal/gomod"
)

// Hints (docs/design/0040-go-source-mode.md "Hints file format", M50
// T5-T6): the main module's gbc.hints gives directives for packages of
// required modules, which cannot be edited. Each hint is applied to the
// dependency package as if it were a //gbc: comment on its target.

// hintPos is the position of line n of the hints file.
func (t *translator) hintPos(n int) token.Position {
	return token.Position{Filename: t.mod.hintsFile, Line: n, Column: 1}
}

func (t *translator) hintErrorf(n int, format string, args ...any) {
	t.errs = append(t.errs, Diag{Pos: t.hintPos(n), Msg: fmt.Sprintf(format, args...)})
}

// applyHints adds the hints of package pi (a package of a required
// module) to t.directives, resolved against its files. A section whose
// version is not the build list's is stale: reported, not applied.
func (t *translator) applyHints(pi int, files []*ast.File) {
	sp := t.srcPkgs[pi]
	if sp.dep == "" {
		return
	}
	for _, sec := range t.mod.hints {
		if sec.Pkg != sp.path {
			continue
		}
		dp, _ := t.mod.deps.Dep(sp.path)
		if v := moduleVersion(dp); v != sec.Version {
			t.warns = append(t.warns, Diag{Pos: t.hintPos(sec.Line), Msg: fmt.Sprintf("stale hints for %s@%s: the build uses %s (update the version after checking the hints)", sec.Pkg, sec.Version, v)})
			continue
		}
		for _, h := range sec.Hints {
			node, siblings := findTarget(files, h.Target)
			if node == nil {
				t.hintErrorf(h.Line, "%s: no %s in %s@%s", h.Dir, h.Target, sec.Pkg, sec.Version)
				continue
			}
			d := h.Dir
			d.Node, d.Pos, d.Hint = node, node.Pos(), fmt.Sprintf("%s:%d", t.mod.hintsFile, h.Line)
			d.SetSiblings(siblings)
			if errs := directive.Validate([]directive.Directive{d}); len(errs) > 0 {
				for _, e := range errs {
					t.hintErrorf(h.Line, "%s", e.Msg)
				}
				continue
			}
			t.directives = append(t.directives, d)
		}
	}
}

// moduleVersion is the build list's version of p's module (a replaced
// module keeps the required version, as go list reports it).
func moduleVersion(p *gomod.Package) string {
	if p == nil || p.Module == nil {
		return "(not in the build)"
	}
	return p.Module.Version
}

// reportHints reports the hints file's parse errors and sections for
// packages the build does not translate (once per translation).
func (t *translator) reportHints() {
	for _, e := range t.mod.hintErrs {
		t.hintErrorf(e.Line, "%s", e.Msg)
	}
	used := map[string]bool{}
	for _, sp := range t.srcPkgs {
		if sp.dep != "" {
			used[sp.path] = true
		}
	}
	for _, sec := range t.mod.hints {
		if !used[sec.Pkg] {
			t.warns = append(t.warns, Diag{Pos: t.hintPos(sec.Line), Msg: fmt.Sprintf("hints for %s: the program does not use that package of another module", sec.Pkg)})
		}
	}
}

// findTarget finds a hint's declaration in a package's files, and for a
// field the names of its struct's fields.
func findTarget(files []*ast.File, tg directive.Target) (ast.Node, []string) {
	for _, f := range files {
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if tg.Kind != directive.Func || d.Name.Name != tg.Name {
					continue
				}
				if tg.Recv == "" && d.Recv == nil {
					return d, nil
				}
				if tg.Recv != "" && d.Recv != nil && len(d.Recv.List) == 1 {
					name, ptr := recvTypeName(d.Recv.List[0].Type)
					if name == tg.Recv && ptr == tg.Ptr {
						return d, nil
					}
				}
			case *ast.GenDecl:
				if d.Tok != token.TYPE {
					continue
				}
				for _, s := range d.Specs {
					ts := s.(*ast.TypeSpec)
					switch tg.Kind {
					case directive.TypeSpec:
						if ts.Name.Name == tg.Name {
							return ts, nil
						}
					case directive.Field, directive.Method:
						if ts.Name.Name != tg.Recv {
							continue
						}
						var list *ast.FieldList
						if st, ok := ts.Type.(*ast.StructType); ok && tg.Kind == directive.Field {
							list = st.Fields
						}
						if it, ok := ts.Type.(*ast.InterfaceType); ok && tg.Kind == directive.Method {
							list = it.Methods
						}
						if list == nil {
							continue
						}
						var names []string
						var found *ast.Field
						for _, fl := range list.List {
							for _, n := range fl.Names {
								names = append(names, n.Name)
								if n.Name == tg.Name {
									found = fl
								}
							}
						}
						if found != nil {
							return found, names
						}
					}
				}
			}
		}
	}
	return nil, nil
}

// recvTypeName is a receiver's type name and whether it is a pointer.
func recvTypeName(e ast.Expr) (string, bool) {
	ptr := false
	if s, ok := e.(*ast.StarExpr); ok {
		e, ptr = s.X, true
	}
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = x.X
	case *ast.IndexListExpr:
		e = x.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name, ptr
	}
	return "", ptr
}

// hintFixes handles diagnostics in packages of required modules
// (M50 T4, T7): their files are read-only, so a suggested fix gets its
// hint form (Fix.Section, Fix.Hint; gbc translate -w never inserts it,
// gbc translate -hints writes it) and the message's "add //gbc:X above
// ..." becomes the gbc.hints entry to add; and each diagnostic is
// reported at its module path and version, "example.com/m@v1.2.0/
// pkg/file.go:12:3", so a dependency's errors sort together per package.
func (t *translator) hintFixes(res *Result) {
	for i := range res.Errors {
		d := &res.Errors[i]
		if f := &d.Fix; f.Directive != "" {
			if k := t.fileByName(f.File); k >= 0 && t.srcPkgs[t.pkgOfFile[k]].dep != "" {
				sp := t.srcPkgs[t.pkgOfFile[k]]
				dp, _ := t.mod.deps.Dep(sp.path)
				f.Section = sp.path + "@" + moduleVersion(dp)
				name, _, _ := strings.Cut(strings.TrimPrefix(f.Directive, directive.Prefix), " ")
				if hint, kind := t.hintTarget(t.files[k], f.Line); directive.Applies(name, kind) {
					f.Hint = hint
				}
				re := regexp.MustCompile(`add ` + regexp.QuoteMeta(f.Directive) + ` above ((?:type|field) [\w.]+ \((?:line \d+|\S+:\d+)\)|line \d+|\S+:\d+)( to [^,)]*)?`)
				if f.Hint != "" {
					d.Msg = re.ReplaceAllString(d.Msg, fmt.Sprintf("add %q to gbc.hints under %s (gbc translate -hints)$2", f.Hint+" "+f.Directive, f.Section))
				} else {
					all := regexp.MustCompile(`add ` + regexp.QuoteMeta(f.Directive) + ` above (line \d+|\S+:\d+)[^)]*`)
					d.Msg = all.ReplaceAllString(d.Msg, fmt.Sprintf("%s at $1 would fix it, but gbc.hints cannot address a statement: replace the function with a gbc-tagged twin in a fork of the module", f.Directive))
				}
				// a statement directive cannot be a hint: not offered
				d.Msg = stmtAltRe.ReplaceAllLiteralString(d.Msg, "")
			}
		}
		d.Pos.Filename = t.depFileName(d.Pos.Filename)
	}
	for i := range res.Warnings {
		res.Warnings[i].Pos.Filename = t.depFileName(res.Warnings[i].Pos.Filename)
	}
}

var stmtAltRe = regexp.MustCompile(`, or //gbc:(clone|take) above (line \d+|\S+:\d+) to [a-z]+`)

// fileByName is the index of the input file named name, or -1.
func (t *translator) fileByName(name string) int {
	for k, n := range t.names {
		if n == name {
			return k
		}
	}
	return -1
}

// depFileName names a file of a required module's package by module
// path, version and path in the module ("example.com/m@v1.2.0/x.go");
// other names are returned as they are.
func (t *translator) depFileName(name string) string {
	k := t.fileByName(name)
	if k < 0 || t.srcPkgs[t.pkgOfFile[k]].dep == "" {
		return name
	}
	dp, _ := t.mod.deps.Dep(t.srcPkgs[t.pkgOfFile[k]].path)
	if dp == nil || dp.Module == nil {
		return name
	}
	dir := dp.Module.Dir
	if dp.Module.Replace != nil && dp.Module.Replace.Dir != "" {
		dir = dp.Module.Replace.Dir
	}
	abs, err := filepath.Abs(name)
	if err != nil || dir == "" {
		return name
	}
	rel, err := filepath.Rel(dir, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return name
	}
	return dp.Module.Path + "@" + dp.Module.Version + "/" + filepath.ToSlash(rel)
}

// hintTarget names the declaration on line n of f as a hints target
// ("func (*T).M", "type T", "field T.f", "method I.M") with its kind,
// or "" when the line holds none (a statement).
func (t *translator) hintTarget(f *ast.File, n int) (string, directive.Kind) {
	line := func(p token.Pos) int { return t.fset.Position(p).Line }
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if line(d.Pos()) != n {
				continue
			}
			if d.Recv == nil || len(d.Recv.List) != 1 {
				return "func " + d.Name.Name, directive.Func
			}
			name, ptr := recvTypeName(d.Recv.List[0].Type)
			if ptr {
				name = "*" + name
			}
			return "func (" + name + ")." + d.Name.Name, directive.Func
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, s := range d.Specs {
				ts := s.(*ast.TypeSpec)
				if line(ts.Pos()) == n || len(d.Specs) == 1 && line(d.Pos()) == n {
					return "type " + ts.Name.Name, directive.TypeSpec
				}
				var list *ast.FieldList
				kind, k := "field ", directive.Field
				switch x := ts.Type.(type) {
				case *ast.StructType:
					list = x.Fields
				case *ast.InterfaceType:
					list, kind, k = x.Methods, "method ", directive.Method
				}
				if list == nil {
					continue
				}
				for _, fl := range list.List {
					if line(fl.Pos()) == n && len(fl.Names) > 0 {
						return kind + ts.Name.Name + "." + fl.Names[0].Name, k
					}
				}
			}
		}
	}
	return "", 0
}
