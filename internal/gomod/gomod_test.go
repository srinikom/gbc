package gomod

import (
	"strings"
	"testing"
)

func TestLoadReplace(t *testing.T) {
	g, err := Load("../../testdata/gosrc/deps/app")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"example.com/greet", "example.com/greet/words"} {
		p, why := g.Dep(path)
		if p == nil {
			t.Fatalf("%s: %s", path, why)
		}
		if mv := p.ModuleVersion(); mv != "example.com/greet => ../greet" {
			t.Errorf("%s: module %q", path, mv)
		}
	}
	for path, want := range map[string]string{
		"strings":          "standard-library",
		"example.com/app":  "main module",
		"example.com/nope": "not reachable",
	} {
		if p, why := g.Dep(path); p != nil || !strings.Contains(why, want) {
			t.Errorf("Dep(%s) = %v, %q; want %q", path, p, why, want)
		}
	}
	if g2, _ := Load("../../testdata/gosrc/deps/app/"); g2 != g {
		t.Error("second Load did not reuse the result")
	}
}

func TestLoadOffline(t *testing.T) {
	_, err := Load("../../testdata/gbcsyntax/pkgs/fail/resolve")
	if err == nil || !strings.Contains(err.Error(), "run go mod download") {
		t.Errorf("err = %v, want the offline hint", err)
	}
}

func TestHasRequires(t *testing.T) {
	if HasRequires([]byte("module m\n\ngo 1.26\n")) || !HasRequires([]byte("module m\nrequire (\n\ta v1\n)\n")) {
		t.Error("HasRequires")
	}
}
