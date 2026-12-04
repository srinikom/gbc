package gofiles

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestList checks file selection on testdata/gosrc/constraints: the gbc
// tag selects which_gbc.go instead of which_go.go; _GOOS suffixes, ignore
// constraints, test files and _ files behave as with the go command.
func TestList(t *testing.T) {
	const dir = "../../testdata/gosrc/constraints"
	if Context(false).GOOS != "linux" {
		t.Skip("expected file lists assume linux")
	}
	for _, c := range []struct {
		tag  bool
		want []string
	}{
		{true, []string{"main.go", "os_linux.go", "which_gbc.go"}},
		{false, []string{"main.go", "os_linux.go", "which_go.go"}},
	} {
		got, err := List(dir, c.tag)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range got {
			if filepath.Dir(p) != filepath.Clean(dir) {
				t.Errorf("%s: not joined to dir", p)
			}
			names = append(names, filepath.Base(p))
		}
		if !reflect.DeepEqual(names, c.want) {
			t.Errorf("tag=%v: got %v, want %v", c.tag, names, c.want)
		}
	}
	if _, err := List(dir+"/missing", true); err == nil {
		t.Error("missing directory: no error")
	}
}

// TestTests (M52 T2) checks test file selection on testdata/gotest/files:
// internal (package calc) and external (package calc_test) test files;
// a _windows suffix, an ignore constraint and an _ file are skipped; the
// gbc tag selects tag_gbc_test.go instead of tag_go_test.go. Without
// the tag the result equals go list's TestGoFiles and XTestGoFiles.
func TestTests(t *testing.T) {
	const dir = "../../testdata/gotest/files"
	if Context(false).GOOS != "linux" {
		t.Skip("expected file lists assume linux")
	}
	base := func(ps []string) []string {
		var out []string
		for _, p := range ps {
			out = append(out, filepath.Base(p))
		}
		return out
	}
	for _, c := range []struct {
		tag           bool
		internal, ext []string
	}{
		{true, []string{"calc_test.go", "tag_gbc_test.go"}, []string{"calc_ext_test.go"}},
		{false, []string{"calc_test.go", "tag_go_test.go"}, []string{"calc_ext_test.go"}},
	} {
		in, ext, err := Tests(dir, "calc", c.tag)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(base(in), c.internal) || !reflect.DeepEqual(base(ext), c.ext) {
			t.Errorf("tag=%v: got %v %v, want %v %v", c.tag, base(in), base(ext), c.internal, c.ext)
		}
	}
	if _, err := exec.LookPath("go"); err == nil {
		cmd := exec.Command("go", "list", "-f", "{{.TestGoFiles}} {{.XTestGoFiles}}", ".")
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		in, ext, _ := Tests(dir, "calc", false)
		if got := fmt.Sprintf("%v %v", base(in), base(ext)); got != strings.TrimSpace(string(out)) {
			t.Errorf("Tests without the tag: %s; go list: %s", got, out)
		}
	}
	if _, _, err := Tests(dir, "other", false); err == nil || !strings.Contains(err.Error(), "expected package other or other_test") {
		t.Errorf("wrong package: err = %v", err)
	}
}
