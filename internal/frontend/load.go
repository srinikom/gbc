package frontend

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gbc/internal/diag"
	"gbc/internal/gofiles"
	"gbc/internal/gomod"
	"gbc/internal/stdscope"
)

// Package loading (docs/design/0013-packages.md): the main package's
// imports are resolved against the module in go.mod and the packages the
// compiler provides; packages are returned in dependency order.

// LoadedPackage is one package of a program.
type LoadedPackage struct {
	Path  string
	Dir   string
	Files []*ast.File
	Main  bool
	Std   bool // a standard-library package written in GBC
}

// Loader resolves and parses the packages of a program.
type Loader struct {
	Fset  *token.FileSet
	Diags *diag.List
	// Builtin reports import paths the compiler provides without source.
	Builtin func(path string) bool
	// Std returns the embedded source files of a standard-library package
	// written in GBC (nil: not a standard-library package).
	Std func(path string) map[string][]byte

	// Library allows a root package that is not package main (gbc check
	// on a library, docs/design/0031-translate-modules.md decision 3):
	// it is loaded with Main false.
	Library bool

	// Overlay replaces files on disk (Go-source mode, 0040).
	Overlay Overlay

	// StdRoot, if set, is the import path of the standard-library
	// package the root is (go run ./stdlib/lower, M53 T3): it is loaded
	// as that library package, so it may import internal packages, and
	// its imports spelled with GoSrcPrefix name library packages.
	StdRoot string

	// Missing maps import paths that could not be resolved to the reason
	// (reported by the type checker at each import).
	Missing map[string]string

	modPath, modRoot string
	modRequires      bool                     // go.mod requires modules: resolved with gomod (M50 T1)
	depMods          map[string]*gomod.Module // the module of each loaded package of a required module
	state            map[string]int           // 1 loading, 2 loaded
	byPath           map[string]*LoadedPackage
	order            []*LoadedPackage
	stack            []string
}

// LoadProgram parses the main package (a directory or files of one
// directory) and every package it imports. With l.Library, the root may
// be a library package.
func (l *Loader) LoadProgram(paths []string) []*LoadedPackage {
	l.state = map[string]int{}
	l.byPath = map[string]*LoadedPackage{}
	l.Missing = map[string]string{}
	files := ParsePathsOverlay(l.Fset, paths, l.Overlay, l.Diags)
	if l.Diags.HasErrors() {
		return nil
	}
	if len(files) == 0 {
		l.Diags.Add(token.Position{}, diag.Syntax, "no Go source files")
		return nil
	}
	dir := paths[0]
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	l.findModule(dir)
	mainPath := "main"
	if l.modRoot != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			if rel, err := filepath.Rel(l.modRoot, abs); err == nil && !strings.HasPrefix(rel, "..") {
				mainPath = l.modPath
				if rel != "." {
					mainPath += "/" + filepath.ToSlash(rel)
				}
			}
		}
	}
	main := &LoadedPackage{Path: mainPath, Dir: dir, Files: files, Main: true}
	if l.Library && files[0].Name.Name != "main" {
		main.Main = false
	}
	if l.StdRoot != "" {
		mainPath = l.StdRoot
		main.Path, main.Std, main.Main = l.StdRoot, true, false
		for _, f := range files {
			for _, s := range f.Imports {
				if path, err := strconv.Unquote(s.Path.Value); err == nil && strings.HasPrefix(path, GoSrcPrefix) {
					s.Path.Value = strconv.Quote(GoSrcStdPath(strings.TrimPrefix(path, GoSrcPrefix)))
				}
			}
		}
	}
	l.state[mainPath] = 1
	l.stack = []string{mainPath}
	l.imports(main)
	l.order = append(l.order, main)
	return l.order
}

// LoadFiles is LoadProgram for already parsed main-package files (no
// module: only compiler-provided packages can be imported).
func (l *Loader) LoadFiles(files []*ast.File) []*LoadedPackage {
	l.state = map[string]int{"main": 1}
	l.byPath = map[string]*LoadedPackage{}
	l.Missing = map[string]string{}
	l.stack = []string{"main"}
	main := &LoadedPackage{Path: "main", Files: files, Main: true}
	l.imports(main)
	l.order = append(l.order, main)
	return l.order
}

// findModule looks for go.mod in dir and its parents.
func (l *Loader) findModule(dir string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	for d := abs; ; d = filepath.Dir(d) {
		data, err := os.ReadFile(filepath.Join(d, "go.mod"))
		if err == nil {
			sc := bufio.NewScanner(bytes.NewReader(data))
			for sc.Scan() {
				f := strings.Fields(sc.Text())
				if len(f) >= 2 && f[0] == "module" {
					l.modPath = strings.Trim(f[1], `"`)
					l.modRoot = d
					l.modRequires = gomod.HasRequires(data)
					return
				}
			}
			l.Diags.Add(token.Position{Filename: filepath.Join(d, "go.mod")}, diag.Syntax, "go.mod has no module line")
			return
		}
		if filepath.Dir(d) == d {
			return
		}
	}
}

// imports loads the packages p imports (depth first, so that the order
// lists every package after its dependencies).
func (l *Loader) imports(p *LoadedPackage) {
	type imp struct {
		path string
		pos  token.Pos
	}
	var imps []imp
	seen := map[string]bool{}
	for _, f := range p.Files {
		for _, s := range f.Imports {
			path, err := strconv.Unquote(s.Path.Value)
			if err != nil || seen[path] {
				continue
			}
			seen[path] = true
			imps = append(imps, imp{path, s.Path.Pos()})
		}
	}
	for _, im := range imps {
		l.load(p, im.path, im.pos)
	}
}

// GoSrcPrefix starts the import paths by which the library's Go sources
// (stdlib/gosrc) import its internal packages: Go's tools allow
// "gbc/stdlib/gosrc/internal/byteorder" there, not "internal/byteorder"
// (docs/design/0014-stdlib.md, amendment of 2026-12-05). The lowering
// drops the prefix.
const GoSrcPrefix = "gbc/stdlib/gosrc/"

// GoSrcVendor is the directory of stdlib/gosrc holding the library's
// copies of Go's vendored packages (M76: golang.org/x/crypto's
// chacha20poly1305 for crypto/hpke). Go's tools reject a vendor
// element in an import path inside a module, so the sources import
// "gbc/stdlib/gosrc/govendor/golang.org/x/crypto/chacha20"; the
// library package is Go's "vendor/golang.org/x/crypto/chacha20"
// (no dot in the first element: never a module's own
// golang.org/x/crypto).
const GoSrcVendor = "govendor/"

// GoSrcStdPath returns the library import path of a stdlib/gosrc
// package directory (relative, slash-separated): "govendor/x" is
// "vendor/x", any other path is itself.
func GoSrcStdPath(rel string) string {
	if r, ok := strings.CutPrefix(rel, GoSrcVendor); ok {
		return "vendor/" + r
	}
	return rel
}

// RespellGoSrcImports rewrites the GoSrcPrefix import paths of lowered
// library source to the library's own paths (GoSrcStdPath).
func RespellGoSrcImports(src []byte) []byte {
	out := bytes.ReplaceAll(src, []byte(`"`+GoSrcPrefix+GoSrcVendor), []byte(`"vendor/`))
	return bytes.ReplaceAll(out, []byte(`"`+GoSrcPrefix), []byte(`"`))
}

// GoSrcDir is the inverse of GoSrcStdPath: the stdlib/gosrc directory
// (relative, slash-separated) of library package path.
func GoSrcDir(path string) string {
	if r, ok := strings.CutPrefix(path, "vendor/"); ok {
		return GoSrcVendor + r
	}
	return path
}

// InternalParent returns the part of import path before its last
// "internal" element ("" for internal/byteorder, "crypto" for
// crypto/internal/boring), and whether path has such an element.
func InternalParent(path string) (string, bool) {
	switch {
	case path == "internal" || strings.HasPrefix(path, "internal/"):
		return "", true
	}
	if i := strings.LastIndex(path, "/internal/"); i >= 0 {
		return path[:i], true
	}
	if strings.HasSuffix(path, "/internal") {
		return strings.TrimSuffix(path, "/internal"), true
	}
	return "", false
}

// internalAllowed is Go's rule for internal packages, applied to the
// embedded library (M67): a library package whose path has an
// "internal" element may be imported only by library packages in the
// tree rooted at the element's parent, never by user code.
func internalAllowed(importer *LoadedPackage, path string) bool {
	if strings.HasPrefix(path, "vendor/") {
		// Go's vendored packages (GoSrcVendor) serve the library only
		return importer.Std
	}
	parent, ok := InternalParent(path)
	if !ok {
		return true
	}
	if !importer.Std {
		return false
	}
	if importer.Path == "testing/cryptotest" && path == "crypto/internal/rand" {
		// Go's cryptotest reaches crypto/internal/rand.SetTestingReader
		// through go:linkname; GBC has no linkname and allows this one
		// import (M76 T7)
		return true
	}
	return parent == "" || importer.Path == parent || strings.HasPrefix(importer.Path, parent+"/")
}

// stdPath reports whether path names a standard-library package: one
// the library provides, or one outside the main module whose first
// element has no dot (Go's library, which GBC may lack: the internal
// rule is reported before "cannot find package", as Go reports it).
func (l *Loader) stdPath(path string) bool {
	if l.Std != nil && l.Std(path) != nil {
		return true
	}
	if l.modPath != "" && (path == l.modPath || strings.HasPrefix(path, l.modPath+"/")) {
		return false
	}
	return !strings.Contains(strings.SplitN(path, "/", 2)[0], ".")
}

func (l *Loader) load(importer *LoadedPackage, path string, pos token.Pos) {
	if l.Builtin != nil && l.Builtin(path) {
		return
	}
	if !internalAllowed(importer, path) && l.stdPath(path) {
		if strings.HasPrefix(path, "vendor/") {
			l.Diags.Errorf(pos, diag.Type, "use of vendored package %s not allowed", path)
			return
		}
		l.Diags.Errorf(pos, diag.Type, "use of internal package %s not allowed", path)
		return
	}
	switch l.state[path] {
	case 2:
		return
	case 1:
		cyc := []string{}
		for i, s := range l.stack {
			if s == path {
				cyc = append(cyc, l.stack[i:]...)
				break
			}
		}
		cyc = append(cyc, path)
		l.Diags.Errorf(pos, diag.Type, "import cycle not allowed: %s", strings.Join(cyc, " imports "))
		return
	}
	var files []*ast.File
	dir, std := "", false
	if l.Std != nil {
		if srcs := l.Std(path); srcs != nil {
			names := make([]string, 0, len(srcs))
			for n := range srcs {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				if f := ParseSource(l.Fset, "gbc-std/"+path+"/"+n, srcs[n], l.Diags); f != nil {
					files = append(files, f)
				}
			}
			dir, std = "gbc-std/"+path, true
		}
	}
	if dir == "" {
		switch {
		case l.modPath != "" && (path == l.modPath || strings.HasPrefix(path, l.modPath+"/")):
			dir = filepath.Join(l.modRoot, filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(path, l.modPath), "/")))
		case stdscope.Package(path) != "":
			l.Missing[path] = stdscope.Package(path) // 0064
			l.state[path] = 2
			return
		case l.modPath == "":
			l.Missing[path] = fmt.Sprintf("cannot find package %q: it is not a GBC standard-library package, and there is no go.mod to resolve it against", path)
			l.state[path] = 2
			return
		case l.modRequires && strings.Contains(strings.SplitN(path, "/", 2)[0], "."):
			// a package of a required module (M50 T1): go list's
			// directory, through the overlay of Go-source mode
			g, err := gomod.Load(l.modRoot)
			if err != nil {
				l.Missing[path] = fmt.Sprintf("cannot find package %q: %v", path, err)
				l.state[path] = 2
				return
			}
			dp, why := g.Dep(path)
			if dp == nil {
				l.Missing[path] = fmt.Sprintf("cannot find package %q: %s", path, why)
				l.state[path] = 2
				return
			}
			dir = dp.Dir
			if dp.Module != nil {
				if l.depMods == nil {
					l.depMods = map[string]*gomod.Module{}
				}
				l.depMods[path] = dp.Module
			}
		default:
			l.Missing[path] = fmt.Sprintf("cannot find package %q: it is neither in module %s nor a GBC standard-library package (go.mod requires no module)", path, l.modPath)
			l.state[path] = 2
			return
		}
		if wd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(wd, dir); err == nil && !strings.HasPrefix(rel, "..") {
				dir = rel
			}
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			l.Missing[path] = fmt.Sprintf("cannot find package %q (no directory %s)", path, dir)
			l.state[path] = 2
			return
		}
		names, err := gofiles.List(dir, true) // build constraints, gbc tag (0040 decision 5)
		if err != nil {
			l.Missing[path] = fmt.Sprintf("cannot load package %q: %v", path, err)
			l.state[path] = 2
			return
		}
		if len(names) == 0 {
			l.Missing[path] = fmt.Sprintf("cannot find package %q (no Go files in %s)", path, dir)
			l.state[path] = 2
			return
		}
		for _, n := range names {
			src, err := l.Overlay.ReadFile(n)
			if err != nil {
				l.Diags.Add(token.Position{Filename: n}, diag.Syntax, err.Error())
				continue
			}
			if f := ParseSource(l.Fset, n, src, l.Diags); f != nil {
				files = append(files, f)
			}
		}
	}
	p := &LoadedPackage{Path: path, Dir: dir, Files: files, Std: std}
	l.state[path] = 1
	l.stack = append(l.stack, path)
	l.imports(p)
	l.stack = l.stack[:len(l.stack)-1]
	l.state[path] = 2
	l.byPath[path] = p
	l.order = append(l.order, p)
}
