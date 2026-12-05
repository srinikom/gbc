package gosrc

import (
	"bytes"
	"strings"
	"testing"
)

// TestBorrowsStruct (M48 T14): testdata/gosrc/borrows_struct.go, a
// //gbc:borrows tokenizer holding a sub-slice of its input and built by
// a constructor, prints what go run prints; the struct borrows and the
// constructor returns it by value with the input's lifetime.
func TestBorrowsStruct(t *testing.T) {
	const file = "../../testdata/gosrc/borrows_struct.go"
	res := Compile([]string{file}, Options{})
	if got, want := buildRun(t, res), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("output\n%s\nwant\n%s", got, want)
	}
	var src string
	for _, l := range res.Lowered {
		src += string(l.Src)
	}
	for _, s := range []string{
		"type Tokenizer[a lifetime] struct {",
		"src view[byte, a]",
		"func NewTokenizer[a lifetime](src view[byte, a]) Tokenizer[a] {",
		"return Tokenizer{src: src}",
		"func (t mut[Tokenizer[a]]) Next() (view[byte, a], bool) {",
	} {
		if !strings.Contains(src, s) {
			t.Errorf("no %q in\n%s", s, src)
		}
	}
}

// TestBorrowsNamed (M55 T2): testdata/gosrc/borrows_named.go, a
// //gbc:borrows k v struct whose fields name their lifetimes, prints what
// go run prints, and lowers to a struct, constructor and method results
// with two lifetimes (docs/design/0049-per-field-lifetimes.md decision 7).
func TestBorrowsNamed(t *testing.T) {
	const file = "../../testdata/gosrc/borrows_named.go"
	res := Compile([]string{file}, Options{})
	if got, want := buildRun(t, res), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("output\n%s\nwant\n%s", got, want)
	}
	var src string
	for _, l := range res.Lowered {
		src += string(l.Src)
	}
	for _, s := range []string{
		"type Pair[k, v lifetime] struct {",
		"key view[byte, k]",
		"val view[byte, v]",
		"func NewPair[k, v lifetime](key view[byte, k], val view[byte, v]) Pair[k, v] {",
		"func (p ref[Pair[k, v]]) Key() view[byte, k] {",
		"func (p ref[Pair[k, v]]) Val() view[byte, v] {",
	} {
		if !strings.Contains(src, s) {
			t.Errorf("no %q in\n%s", s, src)
		}
	}
}

// TestTwinLibrary (M48 T17): testdata/gosrc/twinlib's ring package has
// hand-written GBC twins (Window, whose Go twin's //gbc:result gives the
// same lowered signature, and Same, whose Go twin uses reflect); gbc run
// and go run print the same.
func TestTwinLibrary(t *testing.T) {
	const dir = "../../testdata/gosrc/twinlib"
	res := Compile([]string{dir}, Options{})
	if got, want := buildRun(t, res), goRunDir(t, dir); !bytes.Equal(got, want) {
		t.Errorf("output\n%s\nwant\n%s", got, want)
	}
}
