// Package gofiles selects the source files of a package directory the way
// the go command does (docs/design/0040-go-source-mode.md decision 5,
// M47 T2): //go:build constraints and _GOOS/_GOARCH file name suffixes
// apply, _test.go files and files starting with "_" or "." are skipped
// (Tests selects the _test.go files for gbc test, M52 T2).
//
// GBC compiles with the extra build tag "gbc", so a package can provide
// GBC-specific files (//go:build gbc) beside their Go twins (//go:build
// !gbc). Code that reads a package as Go (the translator's go/types
// check) selects without the tag, exactly as go build does.
//
// Constraints apply only to files found by listing a directory: a file
// named explicitly is always used, as with `go run file.go`.
package gofiles

import (
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Tag is the build tag GBC sets.
const Tag = "gbc"

// Context returns the build context for selecting files: the host
// GOOS/GOARCH (from the environment, as go/build does), cgo disabled
// (GBC never compiles cgo), and the gbc tag when withTag is set.
func Context(withTag bool) *build.Context {
	ctx := build.Default
	ctx.CgoEnabled = false
	ctx.BuildTags = append([]string(nil), ctx.BuildTags...)
	if withTag {
		ctx.BuildTags = append(ctx.BuildTags, Tag)
	}
	return &ctx
}

// List returns the files of dir that the go command would compile for
// the package (with the gbc tag when withTag is set), as sorted paths
// joined to dir. Test files are excluded.
func List(dir string, withTag bool) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	ctx := Context(withTag)
	_, err = os.Stat(filepath.Join(dir, TestMarker))
	tests := err == nil
	var out []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") && !tests {
			continue
		}
		ok, err := ctx.MatchFile(dir, n)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, filepath.Join(dir, n))
		}
	}
	sort.Strings(out)
	return out, nil
}

// TestMarker is a file that makes List include a directory's _test.go
// files: gbc test (internal/gotest, M52 T4) builds a package with its
// tests in a directory of symbolic links that carries it.
const TestMarker = ".gbc-test-package"

// Tests returns the _test.go files of dir that go test would compile
// (with the gbc tag when withTag is set), as sorted paths joined to dir
// (M52 T2): internal holds the files of the package itself (package x),
// external those of the external test package (package x_test). pkg is
// the package's name, from its non-test files; a test file in another
// package is an error, as with go test.
func Tests(dir, pkg string, withTag bool) (internal, external []string, err error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	ctx := Context(withTag)
	fset := token.NewFileSet()
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, "_test.go") {
			continue
		}
		ok, err := ctx.MatchFile(dir, n) // also skips _ and . files
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		p := filepath.Join(dir, n)
		f, err := parser.ParseFile(fset, p, nil, parser.PackageClauseOnly)
		if err != nil {
			return nil, nil, err
		}
		switch f.Name.Name {
		case pkg:
			internal = append(internal, p)
		case pkg + "_test":
			external = append(external, p)
		default:
			return nil, nil, fmt.Errorf("%s: package %s; expected package %s or %s_test", p, f.Name.Name, pkg, pkg)
		}
	}
	sort.Strings(internal)
	sort.Strings(external)
	return internal, external, nil
}
