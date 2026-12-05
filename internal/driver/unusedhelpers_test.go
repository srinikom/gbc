package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestUnusedHelpersDropped (M54 T3, docs/design/0041-c-package-tree.md
// "Amendment (2026-12-05, delegated)"): a helper of a composite type,
// generic instance or named type that nothing names is not emitted. A
// map literal and a lookup generate the map type's helpers together,
// insertion, deletion and in-place update included; only those the
// program uses stay. Every helper defined with external linkage in the
// tree is named by some other part of it, and the program runs.
func TestUnusedHelpersDropped(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(src, []byte(`package main

import "fmt"

type S struct {
	A int
	B string
}

type Box[T any] struct {
	V   T
	Tag string
}

func main() {
	b := Box[S]{V: S{A: 1, B: "b"}, Tag: "t"}
	xs := []S{{A: 1, B: "a"}, {A: 2, B: "x"}}
	m := map[string]S{"k": {A: 1, B: "k"}}
	fmt.Println(m["k"].A + len(xs) + len(b.Tag))
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	r := CompilePaths([]string{src})
	if !r.OK() {
		t.Fatal(r.Diags.String())
	}
	// helper definitions with external linkage: gbc_<kind>_<id>( ... ) {
	defRe := regexp.MustCompile(`(?m)^[^\s#/][^(=;{]*?\b(gbc_[a-z]+_(?:x[0-9a-f]{16}|T_\w+))\([^;]*\{`)
	texts := map[string]string{}
	for _, f := range r.Out.Files {
		texts[f.Path] = f.Src
	}
	for _, u := range r.Out.Units {
		if !u.Runtime {
			texts[u.Name] = u.Src
		}
	}
	defs := map[string]string{} // helper -> the file defining it
	for path, text := range texts {
		for _, m := range defRe.FindAllStringSubmatch(text, -1) {
			defs[m[1]] = path
		}
	}
	if len(defs) == 0 {
		t.Fatal("no helper definitions found")
	}
	// named outside its own definition: the batch units of
	// gbc/instances/ are left out (their declarations are computed from
	// the definitions they include, so they declare every one)
	for name, path := range defs {
		re := regexp.MustCompile(`\b` + name + `\b`)
		n := 0
		for p, text := range texts {
			if !strings.HasPrefix(p, "gbc/instances/all") {
				n += len(re.FindAllStringIndex(text, -1))
			}
		}
		if n < 2 {
			t.Errorf("%s (in %s) is defined but nothing names it", name, path)
		}
	}
	for _, kind := range []string{"gbc_mdel_", "gbc_mmut_"} {
		for name := range defs {
			if strings.HasPrefix(name, kind) {
				t.Errorf("%s is emitted, but the program deletes nothing and updates no entry in place", name)
			}
		}
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(r.Out, exe, BuildOptions{Opt: "-O0"}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).Output()
	if err != nil || string(out) != "4\n" {
		t.Fatalf("output %q, %v", out, err)
	}
}
