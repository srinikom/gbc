package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestUnsupportedUnused (M48 T16): testdata/gosrc/unsupported has a
// dependency-shaped package whose reflect and pointer-identity functions
// are marked //gbc:unsupported and never reached from main. The program
// builds and prints what go run prints; without the directives the same
// module is rejected; a call from main is an error naming the reason and
// the call chain.
func TestUnsupportedUnused(t *testing.T) {
	const fixture = "../../testdata/gosrc/unsupported"
	res := Compile([]string{fixture}, Options{})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, fixture); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}

	// control: without the directives the bodies are compiled and fail
	dir := copyTree(t, fixture)
	file := filepath.Join(dir, "config", "config.go")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	stripped := regexp.MustCompile(`(?m)^//gbc:unsupported .*\n`).ReplaceAll(b, nil)
	if bytes.Equal(stripped, b) {
		t.Fatal("no //gbc:unsupported directive found")
	}
	if err := os.WriteFile(file, stripped, 0o644); err != nil {
		t.Fatal(err)
	}
	res2 := Compile([]string{dir}, Options{})
	if res2.OK() {
		t.Fatal("built without the directives")
	}
	for _, want := range []string{"package reflect", "pointer identity"} {
		if !strings.Contains(res2.Diags.String(), want) {
			t.Errorf("without the directives: no diagnostic containing %q in\n%s", want, res2.Diags)
		}
	}

	// a reachable call is an error at the call, with the chain
	dir = copyTree(t, fixture)
	edit(t, filepath.Join(dir, "main.go"), "c := config.Parse(text)\n", "c := config.Parse(text)\n\tfmt.Println(config.Dump(c.Len()))\n")
	res3 := Compile([]string{dir}, Options{})
	want := `main.go:19:14: error[translate]: call of config.Dump, which is //gbc:unsupported: "uses reflect" (main → config.Dump)`
	if res3.OK() || !strings.Contains(res3.Diags.String(), want) {
		t.Errorf("reachable call: want %q, got\n%s", want, res3.Diags)
	}
}
