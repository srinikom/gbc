// Package gomod resolves a main module's dependencies the way the go
// command does, by running the host `go list` (M50 T1,
// docs/design/0040-go-source-mode.md decision 8). The compiler gains no
// Go dependency: the host toolchain is already required for Go input.
//
// Resolution is offline: `go list` runs with GOPROXY=off, so a module
// that is not in the module cache (or vendored, or replaced by a local
// directory) is an error asking for `go mod download`, never a network
// fetch during a build.
package gomod

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Module is a module of the build list, as go list reports it.
type Module struct {
	Path    string
	Version string
	Dir     string
	Main    bool
	Replace *Module
}

// Package is one package reachable from the main module's packages.
type Package struct {
	ImportPath string
	Dir        string
	Standard   bool
	Module     *Module
	Error      *struct{ Err string }
}

// Graph is the resolved package set of a main module.
type Graph struct {
	Root     string              // the main module's directory
	Packages map[string]*Package // by import path, std packages included
	Order    []string            // import paths, sorted
}

// HasRequires reports whether the go.mod in dir requires any module:
// without requires there is nothing to resolve (and no go list run).
func HasRequires(gomod []byte) bool {
	sc := bufio.NewScanner(bytes.NewReader(gomod))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) > 0 && f[0] == "require" {
			return true
		}
	}
	return false
}

var (
	mu    sync.Mutex
	cache = map[string]*result{} // by module root, test mode and go.mod/go.sum hash
	tests = map[string]bool{}    // module roots whose graph includes their tests' imports
)

// WithTests makes Load include the packages the module's tests import
// (go list -test), for the module rooted at root: gbc test builds a
// package's tests, whose imports may be required only by them (M52 T11;
// maintenance, 2026-12-04). Other builds keep the graph of the module's
// non-test packages.
func WithTests(root string) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return
	}
	mu.Lock()
	tests[abs] = true
	mu.Unlock()
}

type result struct {
	g   *Graph
	err error
}

// Load resolves the packages reachable from the main module rooted at
// root (go list -e -deps ./..., with -test after WithTests(root)). Results are cached per process, keyed by
// the root and the contents of its go.mod, go.sum and vendor/modules.txt.
func Load(root string) (*Graph, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	io.WriteString(h, abs)
	for _, n := range []string{"go.mod", "go.sum", filepath.Join("vendor", "modules.txt")} {
		b, _ := os.ReadFile(filepath.Join(abs, n))
		fmt.Fprintf(h, "\x00%s\x00%d\x00", n, len(b))
		h.Write(b)
	}
	mu.Lock()
	defer mu.Unlock()
	withTests := tests[abs]
	fmt.Fprintf(h, "\x00tests=%v", withTests)
	key := string(h.Sum(nil))
	if r, ok := cache[key]; ok {
		return r.g, r.err
	}
	g, err := list(abs, withTests)
	cache[key] = &result{g, err}
	return g, err
}

func list(root string, withTests bool) (*Graph, error) {
	args := []string{"list", "-e", "-deps", "-json=ImportPath,Dir,Standard,Module,Error"}
	if withTests {
		args = append(args, "-test")
	}
	cmd := exec.Command("go", append(args, "./...")...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS="+goflags())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("cannot resolve the modules go.mod requires: %s", oneLine(msg))
	}
	g := &Graph{Root: root, Packages: map[string]*Package{}}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p Package
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("resolving the dependencies of %s: go list output: %v", root, err)
		}
		if strings.Contains(p.ImportPath, " [") || strings.HasSuffix(p.ImportPath, ".test") {
			continue // -test: a package recompiled for a test, or a test binary
		}
		if _, dup := g.Packages[p.ImportPath]; !dup {
			g.Order = append(g.Order, p.ImportPath)
		}
		pp := p
		g.Packages[p.ImportPath] = &pp
	}
	sort.Strings(g.Order)
	return g, nil
}

// goflags keeps the user's GOFLAGS but never lets go list rewrite go.mod
// or go.sum (-mod=mod would): resolution must not edit the main module.
func goflags() string {
	var keep []string
	for _, f := range strings.Fields(os.Getenv("GOFLAGS")) {
		if f != "-mod=mod" {
			keep = append(keep, f)
		}
	}
	return strings.Join(keep, " ")
}

// oneLine turns a go command error into one line: its first line,
// without the "go: " prefix and the "to add it:" advice, plus how to
// fetch modules when the cause is a module missing offline.
func oneLine(msg string) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(msg), "\n", 2)[0])
	line = strings.TrimPrefix(line, "go: ")
	for _, suf := range []string{"; to add it:", "; to add:", ":"} {
		line = strings.TrimSuffix(line, suf)
	}
	for _, k := range []string{"GOPROXY=off", "missing go.sum entry", "module lookup disabled", "cannot find module"} {
		if strings.Contains(msg, k) {
			return line + " (gbc resolves modules offline: run go mod download)"
		}
	}
	return line
}

// Dep returns the dependency package path (a package of another module,
// not the standard library), or nil with the reason it cannot be used.
func (g *Graph) Dep(path string) (*Package, string) {
	p := g.Packages[path]
	switch {
	case p == nil:
		return nil, fmt.Sprintf("%s is not reachable from the main module's packages (go list -deps)", path)
	case p.Error != nil:
		return nil, oneLine(p.Error.Err)
	case p.Standard || p.Dir == "":
		return nil, fmt.Sprintf("%s is a standard-library package", path)
	case p.Module != nil && p.Module.Main:
		return nil, fmt.Sprintf("%s is in the main module", path)
	}
	return p, ""
}

// ModuleVersion names p's module as path@version (path => dir for a
// local replacement), for diagnostics and cache keys.
func (p *Package) ModuleVersion() string {
	m := p.Module
	if m == nil {
		return ""
	}
	if m.Replace != nil && m.Replace.Version == "" {
		return m.Path + " => " + m.Replace.Path
	}
	if m.Replace != nil {
		return m.Replace.Path + "@" + m.Replace.Version
	}
	return m.Path + "@" + m.Version
}
