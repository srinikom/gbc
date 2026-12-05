package gosrc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/translate"
)

// TestGBCSyntaxWarning (M53 T7 step 1): GBC syntax outside a
// //go:build gbc file still compiles but is deprecated: one warning per
// file, at its first GBC-only construct, unless -gbc-syntax; none for a
// gbc-tagged file, for Go input with a gbc-tagged twin, or for GBC input
// written in plain Go syntax.
func TestGBCSyntaxWarning(t *testing.T) {
	const want = "warning[gbc-syntax]: GBC syntax (mut) outside a //go:build gbc file is deprecated: write the file in Go with //gbc: directives (docs/directives.md), or tag it //go:build gbc beside a //go:build !gbc Go twin; -gbc-syntax silences this warning"
	gbcIn := "../../testdata/gosrc/detect/gbc/main.go"
	for _, lang := range []string{"", "gbc"} {
		res := Compile([]string{gbcIn}, Options{Lang: lang, Check: true})
		if !res.OK() || len(res.Warnings) != 1 {
			t.Fatalf("-lang=%q: ok %v, warnings %v", lang, res.OK(), res.Warnings)
		}
		if got := FormatWarning(res.Warnings[0]); !strings.HasSuffix(got, "testdata/gosrc/detect/gbc/main.go:9:9: "+want) {
			t.Errorf("-lang=%q: %s", lang, got)
		}
	}
	if res := Compile([]string{gbcIn}, Options{Check: true, GBCSyntax: true}); !res.OK() || len(res.Warnings) != 0 {
		t.Errorf("-gbc-syntax: ok %v, warnings %v", res.OK(), res.Warnings)
	}
	if res := Compile([]string{"../../testdata/gosrc/detect/mixed"}, Options{Check: true}); !res.OK() || len(res.Warnings) != 0 {
		t.Errorf("Go input with a gbc-tagged twin: ok %v, warnings %v", res.OK(), res.Warnings)
	}

	// a package of two GBC-syntax files: one warning each, in file
	// order; a gbc-tagged file given by name: none
	dir := t.TempDir()
	write := func(name, src string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("a.go", "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(size(&\"abc\")) }\n")
	write("b.go", "package main\n\nfunc size(s ref[string]) int { return len(*s) }\n")
	res := Compile([]string{dir}, Options{Check: true})
	if !res.OK() || len(res.Warnings) != 2 {
		t.Fatalf("two files: ok %v, warnings %v\n%s", res.OK(), res.Warnings, res.Diags.String())
	}
	for i, w := range []string{"a.go:5:32: warning[gbc-syntax]: GBC syntax (&literal)", "b.go:3:13: warning[gbc-syntax]: GBC syntax (ref)"} {
		if got := FormatWarning(res.Warnings[i]); !strings.Contains(got, w) {
			t.Errorf("warning %d: %s, want %s", i, got, w)
		}
	}
	tagged := write("tagged.go", "//go:build gbc\n\npackage main\n\nimport \"fmt\"\n\nfunc show(s ref[string]) { fmt.Println(*s) }\n\nfunc main() { show(&\"x\") }\n")
	if res := Compile([]string{tagged}, Options{Check: true}); !res.OK() || len(res.Warnings) != 0 {
		t.Errorf("gbc-tagged file: ok %v, warnings %v\n%s", res.OK(), res.Warnings, res.Diags.String())
	}
}

// TestGBCSyntaxStrict (M53 T7 step 2, opt-in): with -strict, GBC syntax
// outside a //go:build gbc file is an error (category gbc-syntax) instead
// of a warning; -gbc-syntax still allows it, and a gbc-tagged file or Go
// input is unaffected. Making the error the default is the human's call.
func TestGBCSyntaxStrict(t *testing.T) {
	gbcIn := "../../testdata/gosrc/detect/gbc/main.go"
	res := Compile([]string{gbcIn}, Options{Check: true, Translate: translate.Options{Strict: true}})
	if res.OK() || len(res.Warnings) != 0 {
		t.Fatalf("-strict: ok %v, warnings %v", res.OK(), res.Warnings)
	}
	const want = "testdata/gosrc/detect/gbc/main.go:9:9: error[gbc-syntax]: GBC syntax (mut) outside a //go:build gbc file is rejected by -strict: write the file in Go with //gbc: directives (docs/directives.md), or tag it //go:build gbc beside a //go:build !gbc Go twin; -gbc-syntax allows it"
	if got := res.Diags.String(); !strings.Contains(got, want) {
		t.Errorf("-strict: %s", got)
	}
	if res := Compile([]string{gbcIn}, Options{Check: true, GBCSyntax: true, Translate: translate.Options{Strict: true}}); !res.OK() {
		t.Errorf("-strict -gbc-syntax: %s", res.Diags.String())
	}
	if res := Compile([]string{"../../testdata/gosrc/detect/mixed"}, Options{Check: true, Translate: translate.Options{Strict: true}}); !res.OK() {
		t.Errorf("-strict on Go input with a gbc-tagged twin: %s", res.Diags.String())
	}
}

// TestGBCTaggedPlain (maintenance, 2026-12-04): a gbc-tagged file that
// uses no GBC-only name, given by name, compiles as GBC; it was detected
// as Go and checked against itself as its own twin.
func TestGBCTaggedPlain(t *testing.T) {
	const f = "../../testdata/gosrc/detect/gbc/plain/main.go"
	if l := detect([]string{f}); l != translate.LangGBC {
		t.Errorf("detect: %v, want GBC", l)
	}
	if res := Compile([]string{f}, Options{Check: true}); !res.OK() {
		t.Errorf("%s", res.Diags.String())
	}
}

