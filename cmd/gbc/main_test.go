package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEmitGBCGoldens (M48 T22): gbc translate -emit-gbc keeps the old
// output: for every testdata/translate input, the command prints its
// .gbc.golden translation (with the flags its "// flags:" line names).
func TestEmitGBCGoldens(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the gbc command")
	}
	bin := filepath.Join(t.TempDir(), "gbc")
	if out, err := exec.Command("go", "build", "-o", bin, "gbc/cmd/gbc").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	files, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "translate", "*.go"))
	if len(files) == 0 {
		t.Fatal("no translate inputs")
	}
	flagsRe := regexp.MustCompile(`(?m)^// flags: (.*)$`)
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			src, _ := os.ReadFile(file)
			args := []string{"translate", "-emit-gbc"}
			if m := flagsRe.FindSubmatch(src); m != nil {
				args = append(args, strings.Fields(string(m[1]))...)
			}
			cmd := exec.Command(bin, append(args, file)...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%v\n%s", err, stderr.Bytes())
			}
			want, err := os.ReadFile(strings.TrimSuffix(file, ".go") + ".gbc.golden")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out, want) {
				t.Errorf("gbc translate -emit-gbc differs from %s.gbc.golden:\n%s", strings.TrimSuffix(filepath.Base(file), ".go"), out)
			}
		})
	}
}

// TestRunArgs (maintenance, 2026-12-04): gbc run passes the arguments
// after the package to the program as go run does; it used to read them
// as more input files. The program prints os.Args[1:] the same under
// gbc run and go run, for a file and for a directory.
func TestRunArgs(t *testing.T) {
	for _, c := range []struct {
		args      []string
		pkg, prog []string
	}{
		{[]string{"a.go", "b.go", "x", "y.go"}, []string{"a.go", "b.go"}, []string{"x", "y.go"}},
		{[]string{"dir", "a.go", "x"}, []string{"dir"}, []string{"a.go", "x"}},
		{[]string{"a.go"}, []string{"a.go"}, []string{}},
	} {
		pkg, prog := splitRunArgs(c.args)
		if strings.Join(pkg, " ") != strings.Join(c.pkg, " ") || strings.Join(prog, " ") != strings.Join(c.prog, " ") {
			t.Errorf("splitRunArgs(%q) = %q, %q; want %q, %q", c.args, pkg, prog, c.pkg, c.prog)
		}
	}
	if testing.Short() {
		t.Skip("builds the gbc command")
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "gbc")
	if out, err := exec.Command("go", "build", "-o", bin, "gbc/cmd/gbc").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	dir := filepath.Join(tmp, "prog")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println(len(os.Args)-1, os.Args[1:])
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module prog\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"main.go", "a", "b"},
		{".", "a", "b c", "x.go"},
		{"main.go"},
	} {
		run := func(name string, argv ...string) string {
			cmd := exec.Command(name, argv...)
			cmd.Dir = dir
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%s %q: %v\n%s", name, argv, err, stderr.Bytes())
			}
			return string(out)
		}
		got := run(bin, append([]string{"run"}, args...)...)
		want := run("go", append([]string{"run"}, args...)...)
		if got != want {
			t.Errorf("gbc run %q printed %q, go run printed %q", args, got, want)
		}
	}
}

// TestDefaultOutput: gbc build without -o names the executable after the
// file or the directory; "." used to name it ".", which the linker could
// not write.
func TestDefaultOutput(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ arg, want string }{
		{"prog.go", "prog"},
		{"./myprog", "myprog"},
		{"dir/app/", "app"},
		{".", filepath.Base(wd)},
	} {
		if got := defaultOutput(c.arg); got != c.want {
			t.Errorf("defaultOutput(%q) = %q, want %q", c.arg, got, c.want)
		}
	}
}
