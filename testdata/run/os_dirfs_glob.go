// gocompat

// bmatcuk/doublestar's FilepathGlob shape (M99 T5,
// docs/design/0078-os-net-http-slog-coverage.md decision 4): the
// pattern's literal leading directories become an os.DirFS root, the
// rest is matched while fs.WalkDir walks the tree ("**" matches any
// number of directories), and each match is joined back to the base.
// Symbolic links are listed and not followed, as fs.WalkDir does.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// splitPattern returns the longest leading run of literal directories
// in pattern and the rest (doublestar.SplitPattern).
func splitPattern(p string) (string, string) {
	parts := strings.Split(p, "/")
	i := 0
	for i < len(parts)-1 && !strings.ContainsAny(parts[i], "*?[{") {
		i++
	}
	if i == 0 {
		return ".", p
	}
	return strings.Join(parts[:i], "/"), strings.Join(parts[i:], "/")
}

// match reports whether the slash-separated name matches pattern,
// where a "**" element matches zero or more elements.
func match(pattern, name []string) bool {
	if len(pattern) == 0 {
		return len(name) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(name); i++ {
			if match(pattern[1:], name[i:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(pattern[0], name[0])
	return err == nil && ok && match(pattern[1:], name[1:])
}

func glob(fsys fs.FS, pattern string) ([]string, error) {
	pat := strings.Split(pattern, "/")
	var out []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if match(pat, strings.Split(p, "/")) {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

func filepathGlob(pattern string) ([]string, error) {
	base, rest := splitPattern(filepath.ToSlash(pattern))
	fsys := os.DirFS(base)
	matches, err := glob(fsys, rest)
	if err != nil {
		return nil, err
	}
	for i := range matches {
		matches[i] = filepath.FromSlash(path.Join(base, matches[i]))
	}
	return matches, nil
}

func main() {
	root, err := os.MkdirTemp("", "dirfs-glob")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(root)
	files := []string{"a.txt", "b.go", "src/main.go", "src/util/strings.go", "src/util/notes.txt", "docs/x.md", "docs/deep/er/y.txt"}
	for _, f := range files {
		full := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte(f), 0o644)
	}
	os.Symlink("src", filepath.Join(root, "link"))

	for _, p := range []string{"**/*.go", "src/**/*.txt", "docs/*/*", "*", "**/y.txt", "src/util/*.go", "missing/**"} {
		ms, err := filepathGlob(filepath.Join(root, p))
		for i := range ms {
			ms[i] = strings.TrimPrefix(ms[i], root+"/")
		}
		fmt.Printf("%s: %v %v\n", p, ms, err != nil)
	}

	// reading through the same FS
	fsys := os.DirFS(root)
	b, err := fs.ReadFile(fsys, "src/util/strings.go")
	fmt.Println(string(b), err)
	_, err = fs.ReadFile(fsys, "../etc/passwd")
	fmt.Println(err)
	es, _ := fs.ReadDir(fsys, "docs")
	for _, e := range es {
		fmt.Println(e.Name(), e.IsDir())
	}
}
