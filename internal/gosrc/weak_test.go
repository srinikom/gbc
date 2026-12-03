package gosrc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// TestWeakLinks (M48 T10): testdata/gosrc/weak_links.go (a tree with
// //gbc:weak parent pointers, a doubly linked list with //gbc:weak prev
// pointers) prints what go run prints with -leakcheck, so nothing
// leaks. Control: the same program with strong back pointers
// (//gbc:shared instead of //gbc:weak) leaks the cycles.
func TestWeakLinks(t *testing.T) {
	const file = "../../testdata/gosrc/weak_links.go"
	if got, want := buildRun(t, Compile([]string{file}, Options{})), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
	}

	src, _ := os.ReadFile(file)
	strong := bytes.ReplaceAll(src, []byte("\t//gbc:weak\n"), nil)
	strong = bytes.Replace(strong, []byte("type Node struct"), []byte("//gbc:shared\ntype Node struct"), 1)
	strong = bytes.Replace(strong, []byte("type Elem struct"), []byte("//gbc:shared\ntype Elem struct"), 1)
	in := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(in, strong, 0o644); err != nil {
		t.Fatal(err)
	}
	res := Compile([]string{in}, Options{})
	if !res.OK() {
		t.Fatalf("strong version: %s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1"}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 3 || !strings.Contains(string(out), "leak detected") {
		t.Errorf("strong back pointers: err %v, output %q; want a leak", err, out)
	}
}
