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
