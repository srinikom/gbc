package driver

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/codegen"
)

// Parallel unit compilation (docs/design/0027-build-cache.md decision 2).

// TestBuildJobsIdentical: GBC_JOBS=1 and GBC_JOBS=8 builds of every run
// fixture are byte-identical binaries (-O0 to keep the test fast; gcc
// runs with relative file names, so builds are reproducible).
func TestBuildJobsIdentical(t *testing.T) {
	root := repoRoot(t)
	files, _ := filepath.Glob(filepath.Join(root, "testdata", "run", "*.go"))
	dirs, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "run", "*", "go.mod"))
	for _, d := range dirs {
		files = append(files, filepath.Dir(d))
	}
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, target := range files {
		target := target
		t.Run(strings.TrimSuffix(filepath.Base(target), ".go"), func(t *testing.T) {
			t.Parallel()
			res := CompilePaths([]string{target})
			if !res.OK() {
				t.Fatalf("compile errors:\n%s", res.Diags.String())
			}
			dir := t.TempDir()
			var bins [2][]byte
			for i, jobs := range []int{1, 8} {
				exe := filepath.Join(dir, "prog")
				if err := BuildBinary(res.Out, exe, BuildOptions{Opt: "-O0", LeakCheck: true, Jobs: jobs}); err != nil {
					t.Fatal(err)
				}
				bins[i], _ = os.ReadFile(exe)
			}
			if !bytes.Equal(bins[0], bins[1]) {
				t.Errorf("GBC_JOBS=1 and GBC_JOBS=8 builds differ (%d vs %d bytes)", len(bins[0]), len(bins[1]))
			}
		})
	}
}

// failingCC writes a C compiler wrapper that fails on files matching
// pattern and otherwise runs the real compiler.
func failingCC(t *testing.T, pattern string) string {
	real := os.Getenv("CC")
	if real == "" {
		real = "cc"
	}
	path, err := exec.LookPath(real)
	if err != nil {
		t.Skip("no C compiler")
	}
	script := filepath.Join(t.TempDir(), "cc")
	src := "#!/bin/sh\ncase \"$*\" in " + pattern + ") echo 'injected failure' >&2; exit 1;; esac\nexec " + path + " \"$@\"\n"
	if err := os.WriteFile(script, []byte(src), 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

// TestBuildUnitError: a C compiler error is reported once, for the first
// failing unit with its file name, and leaves no temporary files.
func TestBuildUnitError(t *testing.T) {
	res := CompilePaths([]string{filepath.Join(repoRoot(t), "testdata", "run", "strings.go")})
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	units := res.Out.Units
	if len(units) < 2 || !units[0].Runtime || units[len(units)-1].Runtime {
		t.Fatalf("want the rt unit and a package unit, have %d units", len(units))
	}
	last := len(units) - 1
	lastFile := units[last].Name
	for _, c := range []struct{ pattern, unit string }{
		{"*" + lastFile + "*", "unit " + lastFile + ":"}, // one unit fails
		{"*.c*", "unit gbc/runtime/rt_1.c:"},             // every unit fails: the first is reported
	} {
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		err := BuildBinary(res.Out, filepath.Join(t.TempDir(), "prog"), BuildOptions{CC: failingCC(t, c.pattern), Opt: "-O0", Jobs: 8})
		if err == nil {
			t.Fatalf("%s: build succeeded", c.pattern)
		}
		msg := err.Error()
		if !strings.Contains(msg, c.unit) || strings.Count(msg, "injected failure") != 1 || strings.Count(msg, "C compiler failed") != 1 {
			t.Errorf("%s: error should name %s and report one failure, got:\n%s", c.pattern, c.unit, msg)
		}
		if left, _ := os.ReadDir(tmp); len(left) != 0 {
			t.Errorf("%s: temporary files left: %v", c.pattern, left)
		}
	}
}

// TestUnitSplit: a package whose C exceeds codegen.UnitSplitBytes is
// compiled as several units and behaves the same; so are the instance
// helpers (gbc/instances/all.c, all#2.c, ...).
func TestUnitSplit(t *testing.T) {
	old := codegen.UnitSplitBytes
	codegen.UnitSplitBytes = 4 << 10
	defer func() { codegen.UnitSplitBytes = old }()
	root := repoRoot(t)
	for _, name := range []string{"closures", "generics", "maps"} {
		file := filepath.Join(root, "testdata", "run", name+".go")
		res := CompilePaths([]string{file})
		if !res.OK() {
			t.Fatalf("%s: compile errors:\n%s", name, res.Diags.String())
		}
		units := res.Out.Units
		pkg := ""
		for _, u := range units {
			if strings.Contains(u.Src, "\nint main(int argc") {
				pkg = u.Name // the main package's first part
			}
		}
		parts := 0
		for _, u := range units {
			if u.Name == pkg || strings.HasPrefix(u.Name, strings.TrimSuffix(pkg, ".c")+"#") {
				parts++
			}
		}
		if parts < 2 {
			t.Fatalf("%s: main package in %d unit, want a split", name, parts)
		}
		// instance helpers are batched by the same size (M51 T13)
		inst := 0
		for _, u := range units {
			if strings.HasPrefix(u.Name, "gbc/instances/all") {
				inst++
			}
		}
		if name == "generics" && inst < 2 {
			t.Errorf("%s: instances in %d unit, want a split", name, inst)
		}
		exe := filepath.Join(t.TempDir(), "prog")
		if err := BuildBinary(res.Out, exe, BuildOptions{Opt: "-O1", LeakCheck: true}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, _ := exec.Command(exe).Output()
		want, _ := os.ReadFile(filepath.Join(root, "testdata", "run", name+".out"))
		if !bytes.Equal(got, want) {
			t.Errorf("%s (%d main units): output differs from the golden", name, parts)
		}
	}
}

// TestReleaseOneFile: -release compiles and links the whole program with
// one C compiler command on one file (release.c, which includes the
// tree's units: TestReleaseUnity), and uses no cache
// (docs/design/0027-build-cache.md decision 5).
func TestReleaseOneFile(t *testing.T) {
	res := CompilePaths([]string{filepath.Join(repoRoot(t), "bench", "textproc.go")})
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	var trace strings.Builder
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(res.Out, exe, BuildOptions{Opt: "-O0", Release: true, Trace: &trace}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(trace.String()), "\n")
	if len(lines) != 1 || !strings.HasSuffix(lines[0], " release.c -lm") || strings.Contains(lines[0], " -c ") {
		t.Errorf("want one compile-and-link command of release.c, got:\n%s", trace.String())
	}
	if out, err := exec.Command(exe).Output(); err != nil || len(out) == 0 {
		t.Errorf("release build does not run: %v", err)
	}
}
