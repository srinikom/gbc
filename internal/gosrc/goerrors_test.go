package gosrc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGoTypeErrorPositions (M53 T6): input known to be Go (-lang=go)
// that go/types rejects reports each error at its Go position, in
// go/types' words (category type), a continuation line as a note; a
// syntax error is reported at its position too.
func TestGoTypeErrorPositions(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	src := "package main\n\nfunc main() {\n\tx := 1\n\tvar s string = x\n\t_ = s\n}\n\nfunc f() {}\nfunc f() {}\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Compile([]string{file}, Options{Lang: "go", Cache: "off"})
	got := res.Diags.String()
	for _, want := range []string{
		"main.go:5:17: error[type]: cannot use x (variable of type int) as string value in variable declaration",
		"main.go:10:6: error[type]: f redeclared in this block\n\t" + file + ":9:6: note: other declaration of f",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if n := len(res.Diags.Items); n != 2 {
		t.Errorf("%d diagnostics, want 2:\n%s", n, got)
	}

	bad := filepath.Join(dir, "bad.go")
	if err := os.WriteFile(bad, []byte("package main\n\nfunc main() {\n\tx := \n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res = Compile([]string{bad}, Options{Lang: "go", Cache: "off"})
	if got := res.Diags.String(); !strings.Contains(got, "bad.go:5:1: error[syntax]: expected operand") {
		t.Errorf("syntax error: got\n%s", got)
	}
}
