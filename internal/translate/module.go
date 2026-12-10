package translate

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gbc/internal/directive"
	"gbc/internal/frontend"
	"gbc/internal/gofiles"
	"gbc/internal/gomod"
)

// Multi-package modules (docs/design/0031-translate-modules.md): the root
// package and every local package it reaches through imports are
// translated by one analysis.

// srcPkg is one package of the input, in dependency order.
type srcPkg struct {
	path  string   // import path ("main" for a root outside a module)
	rel   string   // directory relative to the module root ("" outside a module)
	files []string // file names as given / found, sorted
	// dep is the module (path@version, or path => dir) of a package of
	// another module required by go.mod (M50 T1); "" for the main module
	dep string
}

// module describes the go.mod a translation was resolved against.
type module struct {
	root, path string // directory and module path ("" without go.mod)
	gomod      []byte
	// deps resolves packages of required modules (M50 T1, go list);
	// nil when go.mod requires nothing. depErr: go list failed.
	deps   *gomod.Graph
	depErr error
	// hints: the main module's gbc.hints (M50 T5-T6), its name as
	// reported, and its parse errors
	hints     []directive.Section
	hintsFile string
	hintErrs  []directive.HintsError
	// lib: a library package is translated (Options.StdPath): its
	// imports spelled frontend.GoSrcPrefix+P are library packages, not
	// packages of the module (M67)
	lib bool
}

// dep returns the package of a required module for an import path, or
// "" and why it cannot be used ("" reason: not a dependency import).
func (m module) dep(path string) (*gomod.Package, string) {
	if m.path == "" || m.isLocalPath(path) || !strings.Contains(strings.SplitN(path, "/", 2)[0], ".") {
		return nil, ""
	}
	if m.depErr != nil {
		return nil, m.depErr.Error()
	}
	if m.deps == nil {
		return nil, "go.mod requires no module"
	}
	return m.deps.Dep(path)
}

// findModule looks for go.mod in dir and its parents (0013).
func findModule(dir string) (module, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return module{}, err
	}
	for d := abs; ; d = filepath.Dir(d) {
		data, err := os.ReadFile(filepath.Join(d, "go.mod"))
		if err == nil {
			sc := bufio.NewScanner(bytes.NewReader(data))
			for sc.Scan() {
				f := strings.Fields(sc.Text())
				if len(f) >= 2 && f[0] == "module" {
					m := module{root: d, path: strings.Trim(f[1], `"`), gomod: data}
					if gomod.HasRequires(data) {
						m.deps, m.depErr = gomod.Load(d)
					}
					hp := filepath.Join(d, directive.HintsFile)
					if hb, err := os.ReadFile(hp); err == nil {
						m.hintsFile = hp
						if wd, err := os.Getwd(); err == nil {
							if r, err := filepath.Rel(wd, hp); err == nil && !strings.HasPrefix(r, "..") {
								m.hintsFile = r
							}
						}
						m.hints, m.hintErrs = directive.ParseHints(m.hintsFile, hb)
					}
					return m, nil
				}
			}
			return module{}, fmt.Errorf("%s has no module line", filepath.Join(d, "go.mod"))
		}
		if filepath.Dir(d) == d {
			return module{}, nil
		}
	}
}

// isLocalPath reports whether an import path names a package of the
// module.
func (m module) isLocalPath(path string) bool {
	if m.lib && strings.HasPrefix(path, frontend.GoSrcPrefix) {
		return false
	}
	return m.path != "" && (path == m.path || strings.HasPrefix(path, m.path+"/"))
}

// goFilesIn lists the files of a directory that go build would compile
// (build constraints without the gbc tag: the translator reads the
// package as Go; internal/gofiles), sorted.
func goFilesIn(dir string) []string {
	names, _ := gofiles.List(dir, false)
	return names
}

// loadModule resolves the local imports of the root package (files of
// one directory) and returns the packages in dependency order (every
// package after the packages it imports; the root last), with their
// sources.
func loadModule(mod module, rootDir string, rootFiles []string, srcs map[string][]byte) ([]srcPkg, error) {
	rootPath := "main"
	rootRel := ""
	if mod.path != "" {
		abs, err := filepath.Abs(rootDir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(mod.root, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			return []srcPkg{{path: rootPath, files: rootFiles}}, nil
		}
		rootRel = filepath.ToSlash(rel)
		rootPath = mod.path
		if rootRel != "." {
			rootPath += "/" + rootRel
		} else {
			rootRel = ""
		}
	}
	var order []srcPkg
	state := map[string]int{} // 1 loading, 2 done
	var stack []string
	var visit func(path, rel string, files []string) error
	visit = func(path, rel string, files []string) error {
		state[path] = 1
		stack = append(stack, path)
		fset := token.NewFileSet()
		var imps []string
		seen := map[string]bool{}
		for _, f := range files {
			if _, ok := srcs[f]; !ok {
				b, err := os.ReadFile(f)
				if err != nil {
					return err
				}
				srcs[f] = b
			}
			af, err := parser.ParseFile(fset, f, srcs[f], parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, s := range af.Imports {
				p, _ := strconv.Unquote(s.Path.Value)
				if dp, _ := mod.dep(p); (mod.isLocalPath(p) || dp != nil) && !seen[p] {
					seen[p] = true
					imps = append(imps, p)
				}
			}
		}
		sort.Strings(imps)
		for _, p := range imps {
			switch state[p] {
			case 2:
				continue
			case 1:
				var cyc []string
				for i, s := range stack {
					if s == p {
						cyc = append(cyc, stack[i:]...)
						break
					}
				}
				return fmt.Errorf("import cycle not allowed: %s", strings.Join(append(cyc, p), " imports "))
			}
			prel := strings.TrimPrefix(strings.TrimPrefix(p, mod.path), "/")
			dir := filepath.Join(mod.root, filepath.FromSlash(prel))
			depMod := ""
			if dp, _ := mod.dep(p); dp != nil {
				// a package of a required module: its directory from go
				// list; its output goes below _deps/ (0031 layout)
				prel, dir, depMod = "_deps/"+p, dp.Dir, dp.ModuleVersion()
			}
			if wd, err := os.Getwd(); err == nil {
				if r, err := filepath.Rel(wd, dir); err == nil && !strings.HasPrefix(r, "..") {
					dir = r
				}
			}
			pf := goFilesIn(dir)
			if len(pf) == 0 {
				return fmt.Errorf("cannot find package %q (no Go files in %s)", p, dir)
			}
			if err := visit(p, prel, pf); err != nil {
				return err
			}
			if depMod != "" {
				for i := range order {
					if order[i].path == p {
						order[i].dep = depMod
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[path] = 2
		order = append(order, srcPkg{path: path, rel: rel, files: files})
		return nil
	}
	if err := visit(rootPath, rootRel, rootFiles); err != nil {
		return nil, err
	}
	if len(order) == 1 {
		// one package: translated exactly as before modules (0031
		// compatibility: identical output)
		order[0].path, order[0].rel = "main", ""
	}
	return order, nil
}

// modImporter serves the module's packages (already checked, in
// dependency order) and delegates everything else.
type modImporter struct {
	local map[string]*types.Package
	std   types.Importer
	// lib: translating a library package (Options.StdPath), whose
	// imports of frontend.GoSrcPrefix+P are Go's library package P
	// (an internal one: M67, 0014 amendment of 2026-12-05)
	lib bool
	// gosrc is the library's Go source root (root/stdlib/gosrc) when
	// lib: a GoSrcPrefix import naming a library package Go does not
	// have (an internal package of GBC's library, M71's
	// internal/flatecore) is type-checked from its directory
	// there, with this importer, as a library package of the path
	// without the prefix
	gosrc string
	fset  *token.FileSet
}

func (m *modImporter) Import(path string) (*types.Package, error) {
	if p, ok := m.local[path]; ok {
		return p, nil
	}
	if m.lib {
		gosrcPath := strings.HasPrefix(path, frontend.GoSrcPrefix)
		path = frontend.GoSrcStdPath(strings.TrimPrefix(path, frontend.GoSrcPrefix))
		p, err := m.std.Import(path)
		if err != nil && gosrcPath && m.gosrc != "" {
			if gp, gerr := m.importGoSrc(path); gerr == nil {
				return gp, nil
			}
		}
		return p, err
	}
	return m.std.Import(path)
}

// importGoSrc type-checks the Go files (without gbc-tagged ones) of the
// library package path from m.gosrc.
func (m *modImporter) importGoSrc(path string) (*types.Package, error) {
	key := frontend.GoSrcPrefix + path
	if p, ok := m.local[key]; ok {
		return p, nil
	}
	dir := filepath.Join(m.gosrc, filepath.FromSlash(frontend.GoSrcDir(path)))
	names := goFilesIn(dir)
	if len(names) == 0 {
		return nil, fmt.Errorf("no Go files in %s", dir)
	}
	var files []*ast.File
	for _, n := range names {
		f, err := parser.ParseFile(m.fset, n, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	conf := types.Config{Importer: m}
	p, err := conf.Check(path, m.fset, files, nil)
	if err != nil {
		return nil, err
	}
	m.local[key] = p
	return p, nil
}

// outName is the key of an output file: its path relative to the module
// root when several packages are translated, else its base name.
func (t *translator) outName(i int) string {
	base := filepath.Base(t.names[i])
	if len(t.srcPkgs) <= 1 {
		return base
	}
	rel := t.srcPkgs[t.pkgOfFile[i]].rel
	if rel == "" {
		return base
	}
	return rel + "/" + base
}

// local reports whether p is one of the translated packages.
func (t *translator) local(p *types.Package) bool { return p != nil && t.localPkgs[p] }

// global reports whether v is a package-level variable of a translated
// package.
func (t *translator) global(v *types.Var) bool {
	return v != nil && v.Pkg() != nil && t.local(v.Pkg()) && v.Parent() == v.Pkg().Scope()
}

// declared reports whether a package-level name exists in any translated
// package (generated names avoid all of them).
func (t *translator) declared(name string) bool {
	for _, p := range t.pkgs {
		if p.Scope().Lookup(name) != nil {
			return true
		}
	}
	return false
}
