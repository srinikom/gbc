package frontend

// //go:embed (docs/design/0036-files-processes.md decision 3). Before
// type checking, each package-level variable marked //go:embed gets an
// initializer holding the matched files' contents: a string literal, a
// []byte conversion of one, or a call of embed.newFS (an unexported
// function, reachable only through this position-less selector). The
// contents are thus part of the package's C source, which is what the
// build cache keys on (docs/design/0027-build-cache.md). Placement and
// pattern rules and messages are Go's (cmd/compile, cmd/go).

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"gbc/internal/diag"
)

const embedDirective = "//go:embed"

func isEmbedDirective(c *ast.Comment) bool {
	return c.Text == embedDirective || strings.HasPrefix(c.Text, embedDirective+" ") || strings.HasPrefix(c.Text, embedDirective+"\t")
}

// ResolveEmbeds rewrites the //go:embed variables of p's files.
func ResolveEmbeds(fset *token.FileSet, p *LoadedPackage, diags *diag.List) {
	for _, f := range p.Files {
		resolveFileEmbeds(fset, p, f, diags)
	}
}

func resolveFileEmbeds(fset *token.FileSet, p *LoadedPackage, f *ast.File, diags *diag.List) {
	var all []*ast.Comment
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if isEmbedDirective(c) {
				all = append(all, c)
			}
		}
	}
	if len(all) == 0 {
		return
	}
	errorf := func(pos token.Pos, format string, args ...any) {
		diags.Add(fset.Position(pos), diag.Type, fmt.Sprintf(format, args...))
	}
	embedName, imported := "", false
	for _, imp := range f.Imports {
		if imp.Path.Value == `"embed"` {
			imported = true
			embedName = "embed"
			if imp.Name != nil {
				embedName = imp.Name.Name
			}
		}
	}
	used := map[*ast.Comment]bool{}
	directives := func(doc *ast.CommentGroup) []*ast.Comment {
		if doc == nil {
			return nil
		}
		var ds []*ast.Comment
		for _, c := range doc.List {
			if isEmbedDirective(c) {
				ds = append(ds, c)
				used[c] = true
			}
		}
		return ds
	}
	// directives on local variables: Go's error
	ast.Inspect(f, func(n ast.Node) bool {
		fd, ok := n.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			return true
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if gd, ok := n.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				ds := directives(gd.Doc)
				for _, s := range gd.Specs {
					ds = append(ds, directives(s.(*ast.ValueSpec).Doc)...)
				}
				if len(ds) > 0 {
					errorf(gd.Specs[0].(*ast.ValueSpec).Names[0].Pos(), "go:embed cannot apply to var inside func")
				}
			}
			return true
		})
		return false
	})
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			ds := directives(vs.Doc)
			if len(gd.Specs) == 1 && !gd.Lparen.IsValid() {
				ds = append(directives(gd.Doc), ds...)
			}
			if len(ds) == 0 {
				continue
			}
			// errors about the variable point at its name (a // ERROR
			// annotation on the directive line would be a pattern)
			pos := vs.Names[0].Pos()
			switch {
			case !imported:
				errorf(pos, `go:embed only allowed in Go files that import "embed"`)
				continue
			case len(vs.Names) > 1:
				errorf(pos, "go:embed cannot apply to multiple vars")
				continue
			case len(vs.Values) > 0:
				errorf(pos, "go:embed cannot apply to var with initializer")
				continue
			}
			kind := embedKind(vs.Type, embedName)
			if kind == "" {
				errorf(pos, "go:embed cannot apply to var of type %s", exprString(vs.Type))
				continue
			}
			var patterns []string
			bad := false
			for _, d := range ds {
				ps, err := parseEmbedPatterns(strings.TrimPrefix(d.Text, embedDirective))
				if err != "" {
					errorf(pos, "%s", err)
					bad = true
				}
				patterns = append(patterns, ps...)
			}
			if bad {
				continue
			}
			if len(patterns) == 0 {
				errorf(pos, "usage: //go:embed pattern...")
				continue
			}
			dir := p.Dir
			if dir == "" {
				dir = filepath.Dir(fset.Position(f.Pos()).Filename)
			}
			files, ok := embedFiles(dir, patterns, func(msg string) { errorf(pos, "%s", msg) })
			if !ok {
				continue
			}
			vs.Values = []ast.Expr{embedInit(kind, embedName, files, vs.Names[0].Pos(), func(msg string) { errorf(pos, "%s", msg) })}
			if vs.Values[0] == nil {
				vs.Values = nil
			}
		}
	}
	for _, c := range all {
		if !used[c] {
			errorf(c.Pos(), "misplaced go:embed directive")
		}
	}
}

// embedKind is "string", "bytes" or "fs" for the types a //go:embed
// variable may have, "" otherwise.
func embedKind(t ast.Expr, embedName string) string {
	switch t := t.(type) {
	case *ast.Ident:
		if t.Name == "string" {
			return "string"
		}
	case *ast.ArrayType:
		if id, ok := t.Elt.(*ast.Ident); ok && t.Len == nil && (id.Name == "byte" || id.Name == "uint8") {
			return "bytes"
		}
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok && id.Name == embedName && embedName != "_" && t.Sel.Name == "FS" {
			return "fs"
		}
	}
	return ""
}

func exprString(e ast.Expr) string {
	switch e := e.(type) {
	case nil:
		return "untyped"
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return exprString(e.X) + "." + e.Sel.Name
	case *ast.ArrayType:
		if e.Len == nil {
			return "[]" + exprString(e.Elt)
		}
		return "[...]" + exprString(e.Elt)
	case *ast.StarExpr:
		return "*" + exprString(e.X)
	case *ast.MapType:
		return "map[" + exprString(e.Key) + "]" + exprString(e.Value)
	}
	return "this type"
}

// parseEmbedPatterns splits a directive's arguments: space-separated,
// possibly Go-quoted.
func parseEmbedPatterns(s string) ([]string, string) {
	var out []string
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	for s != "" {
		var p string
		switch s[0] {
		case '"', '`':
			q := s[0]
			i := 1
			for i < len(s) && s[i] != q {
				if q == '"' && s[i] == '\\' {
					i++
				}
				i++
			}
			if i >= len(s) {
				return nil, "invalid quoted string in //go:embed: " + s
			}
			u, err := strconv.Unquote(s[:i+1])
			if err != nil {
				return nil, "invalid quoted string in //go:embed: " + s[:i+1]
			}
			p, s = u, s[i+1:]
			if s != "" && !unicode.IsSpace(rune(s[0])) {
				return nil, "invalid quoted string in //go:embed: " + s
			}
		default:
			i := strings.IndexFunc(s, unicode.IsSpace)
			if i < 0 {
				i = len(s)
			}
			p, s = s[:i], s[i:]
		}
		out = append(out, p)
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
	}
	return out, ""
}

// validEmbedPattern is cmd/go's rule: a valid io/fs path other than ".".
func validEmbedPattern(p string) bool {
	if p == "." || p == "" {
		return false
	}
	for _, elem := range strings.Split(p, "/") {
		if elem == "" || elem == "." || elem == ".." {
			return false
		}
	}
	return true
}

// badEmbedName: version-control directories are never embedded.
func badEmbedName(name string) bool {
	switch name {
	case ".bzr", ".hg", ".git", ".svn":
		return true
	}
	return false
}

// embedFiles resolves patterns against dir (cmd/go's resolveEmbed): the
// matched files as slash paths relative to dir, sorted, each with its
// contents; directories contribute their files recursively, skipping
// names starting with '.' or '_' unless the pattern has the all: prefix.
func embedFiles(dir string, patterns []string, errorf func(string)) (map[string]string, bool) {
	files := map[string]string{}
	for _, pattern := range patterns {
		glob, all := strings.CutPrefix(pattern, "all:")
		if _, err := path.Match(glob, ""); err != nil || !validEmbedPattern(glob) {
			errorf("pattern " + pattern + ": invalid pattern syntax")
			return nil, false
		}
		matches, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(glob)))
		if err != nil {
			errorf("pattern " + pattern + ": " + err.Error())
			return nil, false
		}
		count := 0
		for _, m := range matches {
			rel, err := filepath.Rel(dir, m)
			if err != nil {
				continue
			}
			rel = filepath.ToSlash(rel)
			for _, elem := range strings.Split(rel, "/") {
				if badEmbedName(elem) {
					errorf("pattern " + pattern + ": cannot embed " + rel + ": invalid name " + elem)
					return nil, false
				}
			}
			info, err := os.Lstat(m)
			if err != nil {
				errorf("pattern " + pattern + ": " + err.Error())
				return nil, false
			}
			switch {
			case info.Mode().IsRegular():
				data, err := os.ReadFile(m)
				if err != nil {
					errorf("pattern " + pattern + ": " + err.Error())
					return nil, false
				}
				files[rel] = string(data)
				count++
			case info.IsDir():
				n := 0
				err := filepath.WalkDir(m, func(p string, d os.DirEntry, err error) error {
					if err != nil {
						return err
					}
					r, _ := filepath.Rel(dir, p)
					r = filepath.ToSlash(r)
					base := d.Name()
					if p != m {
						if badEmbedName(base) {
							if d.IsDir() {
								return filepath.SkipDir
							}
							return nil
						}
						if !all && (strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_")) {
							if d.IsDir() {
								return filepath.SkipDir
							}
							return nil
						}
						if d.IsDir() {
							if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
								return filepath.SkipDir // another module
							}
							return nil
						}
					}
					if d.IsDir() {
						return nil
					}
					if !d.Type().IsRegular() {
						return &embedErr{"cannot embed irregular file " + r}
					}
					data, err := os.ReadFile(p)
					if err != nil {
						return err
					}
					files[r] = string(data)
					n++
					return nil
				})
				if err != nil {
					errorf("pattern " + pattern + ": " + err.Error())
					return nil, false
				}
				if n == 0 {
					errorf("pattern " + pattern + ": cannot embed directory " + rel + ": contains no embeddable files")
					return nil, false
				}
				count += n
			default:
				errorf("pattern " + pattern + ": cannot embed irregular file " + rel)
				return nil, false
			}
		}
		if count == 0 {
			errorf("pattern " + pattern + ": no matching files found")
			return nil, false
		}
	}
	return files, true
}

type embedErr struct{ msg string }

func (e *embedErr) Error() string { return e.msg }

// embedInit is the initializer of a //go:embed variable of the given kind.
func embedInit(kind, embedName string, files map[string]string, pos token.Pos, errorf func(string)) ast.Expr {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	lit := func(s string) *ast.BasicLit {
		return &ast.BasicLit{ValuePos: pos, Kind: token.STRING, Value: strconv.Quote(s)}
	}
	switch kind {
	case "string", "bytes":
		if len(names) != 1 {
			t := "string"
			if kind == "bytes" {
				t = "[]byte"
			}
			errorf("invalid go:embed: multiple files for type " + t)
			return nil
		}
		if kind == "string" {
			return lit(files[names[0]])
		}
		return &ast.CallExpr{Fun: &ast.ArrayType{Lbrack: pos, Elt: ast.NewIdent("byte")}, Lparen: pos, Args: []ast.Expr{lit(files[names[0]])}, Rparen: pos}
	}
	// embed.FS: every file and every directory above one ("d/")
	dirs := map[string]bool{}
	for _, n := range names {
		for d := path.Dir(n); d != "."; d = path.Dir(d) {
			dirs[d+"/"] = true
		}
	}
	for d := range dirs {
		names = append(names, d)
	}
	sort.Strings(names)
	nameList := &ast.CompositeLit{Type: &ast.ArrayType{Lbrack: pos, Elt: ast.NewIdent("string")}, Lbrace: pos, Rbrace: pos}
	dataList := &ast.CompositeLit{Type: &ast.ArrayType{Lbrack: pos, Elt: ast.NewIdent("string")}, Lbrace: pos, Rbrace: pos}
	for _, n := range names {
		nameList.Elts = append(nameList.Elts, lit(n))
		dataList.Elts = append(dataList.Elts, lit(files[n]))
	}
	fn := &ast.SelectorExpr{X: &ast.Ident{NamePos: pos, Name: embedName}, Sel: &ast.Ident{Name: "newFS"}}
	return &ast.CallExpr{Fun: fn, Lparen: pos, Args: []ast.Expr{nameList, dataList}, Rparen: pos}
}
