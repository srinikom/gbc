package gofiles

import (
	"path/filepath"
	"reflect"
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
