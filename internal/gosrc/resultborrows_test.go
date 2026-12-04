package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestResultBorrows (M48 T13): testdata/gosrc/result_borrows.go's
// accessors return pointers (and a sub-slice) into the receiver's slice
// through //gbc:result borrows(inv); the program prints what go run
// prints, the signatures borrow the named parameter only, and without
// the directives the methods are rejected (0025 infers functions only).
func TestResultBorrows(t *testing.T) {
	const file = "../../testdata/gosrc/result_borrows.go"
	res := Compile([]string{file}, Options{})
	if got, want := buildRun(t, res), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("output\n%s\nwant\n%s", got, want)
	}
	var src string
	for _, l := range res.Lowered {
		src += string(l.Src)
	}
	for _, sig := range []string{
		"func (inv mut[Inventory]) At(i int) mut[Item] {",
		"func (inv ref[Inventory]) Get(i int) ref[Item] {",
		"func (inv ref[Inventory]) Rest() view[Item] {",
		"func nth[a lifetime](xs mutview[Item, a], label ref[string]) mut[Item, a] {",
	} {
		if !strings.Contains(src, sig) {
			t.Errorf("no %q in\n%s", sig, src)
		}
	}
	// control: the same program without the directives
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(t.TempDir(), "plain.go")
	os.WriteFile(plain, bytes.ReplaceAll(b, []byte("//gbc:result borrows"), []byte("// borrows")), 0o644)
	res2 := Compile([]string{plain}, Options{})
	if res2.OK() || !strings.Contains(res2.Diags.String(), "cannot outlive a borrow") {
		t.Errorf("without the directives: want the borrow rejection, got\n%s", res2.Diags.String())
	}
}
