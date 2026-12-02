// Package gofiles selects the source files of a package directory the way
// the go command does (docs/design/0040-go-source-mode.md decision 5,
// M47 T2): //go:build constraints and _GOOS/_GOARCH file name suffixes
// apply, _test.go files and files starting with "_" or "." are skipped.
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
	"go/build"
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
	var out []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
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
