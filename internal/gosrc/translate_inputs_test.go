package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gbc/internal/translate"
)

// TestTranslateInputsAsGo (M47 T10): every translator input runs as a
// Go-source program: the files and module fixtures of testdata/translate
// (with their // flags), and the textkit library through its Go client
// (textkit.gomain as the module's cmd/main.go, and gbc check on the
// library). Each is read as Go (no fallback to GBC) and prints what go
// run prints.
func TestTranslateInputsAsGo(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs every translator input")
	}
	const root = "../../testdata/translate/"
	type input struct{ name, path, goDir string }
	var inputs []input
	files, _ := filepath.Glob(root + "*.go")
	for _, f := range files {
		inputs = append(inputs, input{name: filepath.Base(f), path: f})
	}
	mods, _ := filepath.Glob(root + "mod/*")
	for _, d := range mods {
		if st, err := os.Stat(d); err != nil || !st.IsDir() || strings.HasSuffix(d, ".golden") || filepath.Base(d) == "fail" {
			continue
		}
		inputs = append(inputs, input{name: "mod/" + filepath.Base(d), path: d, goDir: d})
	}
	if len(files) < 30 || len(inputs)-len(files) < 8 {
		t.Fatalf("%d files, %d modules: the fixture layout changed", len(files), len(inputs)-len(files))
	}
	// the library with its Go client in a copy of the module
	lib := filepath.Join(t.TempDir(), "textkit")
	if err := os.CopyFS(lib, os.DirFS(root+"lib/textkit")); err != nil {
		t.Fatal(err)
	}
	client, err := os.ReadFile(root + "lib/textkit.gomain")
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(lib, "cmd"), 0o755)
	if err := os.WriteFile(filepath.Join(lib, "cmd", "main.go"), client, 0o644); err != nil {
		t.Fatal(err)
	}
	inputs = append(inputs, input{name: "lib/textkit", path: filepath.Join(lib, "cmd"), goDir: filepath.Join(lib, "cmd")})

	// inputs whose lines Go prints in no fixed order: compared as sorted
	// lines (the golden files of testdata/translate fix gbc's own order)
	unordered := map[string]string{
		"context.go": "context.AfterFunc runs its callback on its own goroutine, so \"after\" races with main's prints",
	}
	for _, in := range inputs {
		t.Run(in.name, func(t *testing.T) {
			t.Parallel()
			res := Compile([]string{in.path}, Options{Translate: inputFlags(t, in.path)})
			if res.Lang != translate.LangGo || res.Fallback != "" {
				t.Fatalf("read as %v (fallback %q), want Go", res.Lang, res.Fallback)
			}
			got := buildRun(t, res)
			var want []byte
			if in.goDir != "" {
				want = goRunDir(t, in.goDir)
			} else {
				want = goRun(t, in.path)
			}
			if _, ok := unordered[in.name]; ok {
				if !slices.Equal(sortedLines(string(got)), sortedLines(string(want))) {
					t.Errorf("gbc printed\n%s\ngo run printed (as sorted lines: %s)\n%s", got, unordered[in.name], want)
				}
				return
			}
			if !bytes.Equal(got, want) {
				t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
			}
		})
	}
	t.Run("lib/textkit check", func(t *testing.T) {
		res := Compile([]string{lib}, Options{Lang: "go", Check: true})
		if !res.OK() || res.Lang != translate.LangGo {
			t.Errorf("lang %v, errors:\n%s", res.Lang, res.Diags.String())
		}
	})
}

// inputFlags reads the // flags line of a file, or of a directory's Go
// files.
func inputFlags(t *testing.T, path string) translate.Options {
	t.Helper()
	files := []string{path}
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		files, _ = filepath.Glob(filepath.Join(path, "*.go"))
	}
	var all []byte
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, b...)
	}
	return fixtureFlags(all)
}
