package gosrc

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// TestIfaceMutDirective (M48 T12): testdata/gosrc/ifacemut declares
// store.Store with Add marked //gbc:mut, implemented by a mutating
// (*counter.Counter).Add in another package. With the directive the
// program prints what go run prints and Add is mut in the lowered
// interface; without it the implementation is an error at its Go line
// that names the interface method and suggests the directive.
func TestIfaceMutDirective(t *testing.T) {
	const fixture = "../../testdata/gosrc/ifacemut"
	res := Compile([]string{fixture}, Options{})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, fixture); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}
	var iface string
	for _, l := range res.Lowered {
		if strings.HasSuffix(l.Pkg, "/store") {
			iface = string(l.Src)
		}
	}
	// name keeps Go's owned mode: store has no implementation of its
	// own to borrow it from (M49 rule 1)
	for _, want := range []string{"Add(mut, name string, n int)", "Total() int"} {
		if !strings.Contains(iface, want) {
			t.Errorf("missing %q in the lowered store package:\n%s", want, iface)
		}
	}

	dir := copyTree(t, fixture)
	edit(t, filepath.Join(dir, "store", "store.go"), "\t//gbc:mut\n", "")
	res2 := Compile([]string{dir}, Options{})
	if res2.OK() {
		t.Fatal("compiled without //gbc:mut; want an error at (*Counter).Add")
	}
	const msg = "(*Counter).Add mutates its receiver, but Store.Add (store/store.go:7) is read-only; add //gbc:mut above it"
	impl := filepath.Join(dir, "counter", "counter.go")
	found := false
	for _, d := range res2.Diags.Items {
		abs, _ := filepath.Abs(d.Pos.Filename)
		if abs == impl && d.Pos.Line == 11 && d.Msg == msg {
			found = true
		}
	}
	if !found || len(res2.Diags.Items) != 1 {
		t.Errorf("want only %q at counter/counter.go:11, got:\n%s", msg, res2.Diags)
	}
}
