// Package stdlib holds the GBC standard-library packages written in GBC
// (docs/design/0014-stdlib.md). The sources live in _src/<import path>/
// (a directory the Go tool ignores) and are embedded in the compiler.
package stdlib

import (
	"embed"
	"io/fs"
	"path"
)

//go:embed _src
var src embed.FS

// Files returns the source files of the standard-library package with the
// given import path, or nil if there is none.
func Files(importPath string) map[string][]byte {
	dir := path.Join("_src", importPath)
	ents, err := fs.ReadDir(src, dir)
	if err != nil {
		return nil
	}
	out := map[string][]byte{}
	for _, e := range ents {
		if e.IsDir() || path.Ext(e.Name()) != ".go" {
			continue
		}
		data, err := src.ReadFile(path.Join(dir, e.Name()))
		if err == nil {
			out[e.Name()] = data
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
