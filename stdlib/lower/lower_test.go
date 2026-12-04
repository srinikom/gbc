package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// TestLoweredCurrent (M53 T3): the checked-in GBC of every package
// written in Go is its current lowering (go run ./stdlib/lower updates
// it), and the package directory holds no other .go file.
func TestLoweredCurrent(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, p := range Packages {
		files, err := Lower(root, p)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, "stdlib", "_src", filepath.FromSlash(p))
		have, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		sort.Strings(have)
		for _, f := range have {
			if _, ok := files[filepath.Base(f)]; !ok {
				t.Errorf("%s: not generated from stdlib/gosrc/%s (go run ./stdlib/lower)", f, p)
			}
		}
		names := make([]string, 0, len(files))
		for n := range files {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			got, err := os.ReadFile(filepath.Join(dir, n))
			if err != nil || !bytes.Equal(got, files[n]) {
				t.Errorf("stdlib/_src/%s/%s is out of date: run go run ./stdlib/lower", p, n)
			}
		}
	}
}
