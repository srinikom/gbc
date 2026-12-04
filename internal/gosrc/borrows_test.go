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
