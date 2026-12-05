package gosrc

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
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

	for _, in := range inputs {
		t.Run(in.name, func(t *testing.T) {
			t.Parallel()
			res := Compile([]string{in.path}, Options{Translate: inputFlags(t, in.path)})
			if res.Lang != translate.LangGo || res.Fallback != "" {
				t.Fatalf("read as %v (fallback %q), want Go", res.Lang, res.Fallback)
			}
			// stdout and exit status must both equal Go's: an input may
			// end in a deliberate run-time panic (struct_offsets.go's
			// out-of-range index through a rewritten field)
			got, gotCode := buildRunStatus(t, res)
			want, wantCode := goBuildRunStatus(t, in.path, in.goDir)
			if !bytes.Equal(got, want) || gotCode != wantCode {
				t.Errorf("gbc printed (exit %d)\n%s\ngo printed (exit %d)\n%s", gotCode, got, wantCode, want)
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

// buildRunStatus builds res and returns its stdout and exit status (a
// failure to start or a signal fails the test).
func buildRunStatus(t *testing.T, res *Result) ([]byte, int) {
	t.Helper()
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1"}); err != nil {
		t.Fatal(err)
	}
	return runStatus(t, exe)
}

// goBuildRunStatus builds the Go program (a file, or the package in dir
// when dir is set) with go build, so the exit status is the program's
// own (go run reports 1 for any failure), and runs it.
func goBuildRunStatus(t *testing.T, file, dir string) ([]byte, int) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "goprog")
	var cmd *exec.Cmd
	if dir != "" {
		cmd = exec.Command("go", "build", "-o", exe, ".")
		cmd.Dir = dir
	} else {
		abs, _ := filepath.Abs(file)
		cmd = exec.Command("go", "build", "-o", exe, abs)
		cmd.Dir = t.TempDir()
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s%s: %v\n%s", file, dir, err, out)
	}
	return runStatus(t, exe)
}

func runStatus(t *testing.T, exe string) ([]byte, int) {
	t.Helper()
	cmd := exec.Command(exe)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err == nil {
		return out, 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() > 0 {
		return out, ee.ExitCode()
	}
	t.Fatalf("%s: %v\n%s", exe, err, out)
	return nil, 0
}
