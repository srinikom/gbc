package translate

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

// TestNilableStdTypesBoxed (maintenance fix of 2026-12-10): a library
// type with a method that accepts a nil receiver (ref[T, nil] or
// mut[T, nil]) gives nil a meaning, so the translator must keep Go's
// *T as a box that can be nil (stdBoxed), not the never-nil value
// stdPtr gives other library pointers (var z *net.UDPAddr; z.String()
// printed ":0" where Go prints "<nil>").
func TestNilableStdTypesBoxed(t *testing.T) {
	recv := regexp.MustCompile(`(?m)^func \(\w+ (?:ref|mut)\[([A-Z]\w*), nil\]\)`)
	root := filepath.Join("..", "..", "stdlib", "_src")
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, filepath.Dir(path))
		for _, m := range recv.FindAllSubmatch(src, -1) {
			seen[filepath.ToSlash(rel)+"."+string(m[1])] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("no nil-able receivers found in stdlib/_src")
	}
	for _, n := range names {
		if !stdBoxed[n] {
			t.Errorf("%s has a nil-able receiver but is not in stdBoxed: a Go nil *%s would become a zero value", n, n)
		}
	}
}
