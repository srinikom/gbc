package gosrc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

const translateDir = "../../testdata/translate/"

// buildRun builds a compiled program and returns its stdout.
func buildRun(t *testing.T, res *Result) []byte {
	t.Helper()
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1"}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return out
}

// goRun returns what go run prints for a Go file.
func goRun(t *testing.T, file string) []byte {
	t.Helper()
	abs, _ := filepath.Abs(file)
	cmd := exec.Command("go", "run", abs)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go run %s: %v", file, err)
	}
	return out
}

// TestCompileGoInput (M47 T4): a Go program is detected as Go, lowered in
// memory and compiled; the binary prints what go run prints.
func TestCompileGoInput(t *testing.T) {
	in := translateDir + "basics.go"
	res := Compile([]string{in}, Options{})
	if res.Lang != translate.LangGo || len(res.Lowered) == 0 {
		t.Fatalf("lang %v with %d lowered files, want go", res.Lang, len(res.Lowered))
	}
	if got, want := buildRun(t, res), goRun(t, in); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
	}
}

// TestCompileWritesNothing (M47 T4): compiling Go input writes no file:
// the translator's own check and the compilation read the lowered text
// through an overlay (TMPDIR stays empty, the source is unchanged).
func TestCompileWritesNothing(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	src := t.TempDir()
	in := filepath.Join(src, "main.go")
	data, err := os.ReadFile(translateDir + "basics.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	res := Compile([]string{in}, Options{})
	if !res.OK() || res.Lang != translate.LangGo {
		t.Fatalf("lang %v, errors:\n%s", res.Lang, res.Diags.String())
	}
	ents, _ := os.ReadDir(tmp)
	if len(ents) != 0 {
		t.Errorf("TMPDIR has %d entries after compiling, e.g. %s", len(ents), ents[0].Name())
	}
	ents, _ = os.ReadDir(src)
	if after, _ := os.ReadFile(in); len(ents) != 1 || !bytes.Equal(after, data) {
		t.Errorf("source directory changed: %d entries", len(ents))
	}
}

// TestCompileLang covers -lang: GBC syntax is detected as GBC; forcing
// gbc on Go input reads it as GBC (and fails here: pointer receivers);
// an unknown value is an error.
func TestCompileLang(t *testing.T) {
	gbcIn := "../../testdata/gosrc/detect/gbc/main.go"
	if res := Compile([]string{gbcIn}, Options{}); res.Lang != translate.LangGBC || !res.OK() || res.Lowered != nil {
		t.Errorf("GBC input: lang %v, ok %v, lowered %d", res.Lang, res.OK(), len(res.Lowered))
	}
	goIn := translateDir + "bank.go" // pointer receivers: not GBC
	if res := Compile([]string{goIn}, Options{Lang: "gbc"}); res.OK() || res.Lang != translate.LangGBC {
		t.Errorf("-lang=gbc on Go input: lang %v, ok %v", res.Lang, res.OK())
	}
	if res := Compile([]string{goIn}, Options{Lang: "go", Translate: translate.Options{RC: true}}); !res.OK() || res.Lang != translate.LangGo {
		t.Errorf("-lang=go -rc: lang %v, errors:\n%s", res.Lang, res.Diags.String())
	}
	if res := Compile([]string{goIn}, Options{Lang: "rust"}); res.OK() || !strings.Contains(res.Diags.String(), "-lang must be") {
		t.Errorf("-lang=rust: %s", res.Diags.String())
	}
}

// TestCompileTranslateErrors: Go input the translator cannot lower is
// reported at Go positions in the translate category.
func TestCompileTranslateErrors(t *testing.T) {
	res := Compile([]string{translateDir + "bank.go"}, Options{}) // needs -rc
	if res.OK() || res.Lang != translate.LangGo {
		t.Fatalf("lang %v, ok %v", res.Lang, res.OK())
	}
	s := res.Diags.String()
	if !strings.Contains(s, "bank.go:38:11: error[translate]: cannot translate:") {
		t.Errorf("diagnostics:\n%s", s)
	}
}

// TestCompileFallback: a program in Go syntax using GBC library
// signatures (strconv.Atoi(&s)) is detected as Go, fails Go's type check
// and is compiled as GBC (until M53).
func TestCompileFallback(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "main.go")
	src := "package main\n\nimport (\n\t\"fmt\"\n\t\"strconv\"\n)\n\nfunc main() {\n\ts := \"42\"\n\tn, err := strconv.Atoi(&s)\n\tfmt.Println(n+1, err == nil)\n}\n"
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Compile([]string{in}, Options{})
	if res.Lang != translate.LangGBC || res.Fallback == "" {
		t.Fatalf("lang %v, fallback %q", res.Lang, res.Fallback)
	}
	if got := buildRun(t, res); string(got) != "43 true\n" {
		t.Errorf("printed %q", got)
	}
	if res := Compile([]string{in}, Options{Lang: "go"}); res.OK() {
		t.Error("-lang=go accepted a program Go rejects")
	}
}

// goRunDir returns what go run . prints in a module directory.
func goRunDir(t *testing.T, dir string) []byte {
	t.Helper()
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go run . in %s: %v", dir, err)
	}
	return out
}

// TestMixedPackages (M47 T5): packages with a gbc/!gbc pair are Go input;
// the Go files are lowered, the gbc-tagged GBC files are checked with
// them, and the program prints what go run prints (the !gbc twin).
func TestMixedPackages(t *testing.T) {
	for _, dir := range []string{"../../testdata/gosrc/mixed", "../../testdata/gosrc/constraints", "../../testdata/gosrc/detect/mixed"} {
		t.Run(strings.TrimPrefix(dir, "../../testdata/gosrc/"), func(t *testing.T) {
			res := Compile([]string{dir}, Options{})
			if res.Lang != translate.LangGo {
				t.Fatalf("lang %v (fallback %q), want go", res.Lang, res.Fallback)
			}
			got := buildRun(t, res)
			want := goRunDir(t, dir)
			if filepath.Base(dir) == "constraints" {
				// the tagged files say which compiler selected them
				want = bytes.ReplaceAll(want, []byte("go"), []byte("gbc"))
			}
			if !bytes.Equal(got, want) {
				t.Errorf("gbc printed %q, want %q", got, want)
			}
		})
	}
}

// TestMixedErrors: an error in a gbc-tagged GBC file is reported at its
// own position; a GBC twin whose modes differ from those inferred from
// the !gbc twin is reported once at the Go declaration, with both
// signatures, and not at the call sites.
func TestMixedErrors(t *testing.T) {
	copyFixture := func(t *testing.T) string {
		dir := t.TempDir()
		ents, err := os.ReadDir("../../testdata/gosrc/mixed")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			b, err := os.ReadFile(filepath.Join("../../testdata/gosrc/mixed", e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	edit := func(t *testing.T, file, old, new string) {
		b, err := os.ReadFile(file)
		if err != nil || !bytes.Contains(b, []byte(old)) {
			t.Fatalf("%s: %q not found (%v)", file, old, err)
		}
		if err := os.WriteFile(file, bytes.Replace(b, []byte(old), []byte(new), 1), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("gbc file", func(t *testing.T) {
		dir := copyFixture(t)
		edit(t, filepath.Join(dir, "counter_gbc.go"), "c.names[:]", "c.names")
		s := Compile([]string{dir}, Options{}).Diags.String()
		if !strings.Contains(s, "counter_gbc.go:17:24: error[translate]: type: cannot use c.names (type []string) as type view[string]") {
			t.Errorf("diagnostics:\n%s", s)
		}
	})
	t.Run("mode mismatch", func(t *testing.T) {
		dir := copyFixture(t)
		file := filepath.Join(dir, "counter_gbc.go")
		edit(t, file, "Add(s ref[string])", "Add(s string)")
		edit(t, file, "clone(*s))", "s)")
		res := Compile([]string{dir}, Options{})
		if s := res.Diags.String(); res.OK() || !strings.Contains(s, "counter_go.go:5:19: error[translate]: cannot translate: the gbc twin counter_gbc.go:9 declares (c mut[Counter]) Add(s string), but this function lowers to (c mut[Counter]) Add(s ref[string])") || strings.Contains(s, "main.go") {
			t.Errorf("diagnostics:\n%s", s)
		}
	})
}
