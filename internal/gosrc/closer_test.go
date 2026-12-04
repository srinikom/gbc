package gosrc

import (
	"bytes"
	"strings"
	"testing"
)

// TestCloser (M48 T15): testdata/gosrc/closer, whose Resource.Close is
// //gbc:closer, calls Close explicitly, via defer, not at all, twice, and
// leaves it to an early return and a panic. GBC prints what the correct
// Go twin (closer_correct.go: every resource closed exactly once)
// prints, while go run of the original differs (it never closes three of
// them and closes one twice).
func TestCloser(t *testing.T) {
	const dir = "../../testdata/gosrc/closer"
	res := Compile([]string{dir}, Options{})
	got := buildRun(t, res)
	want := goRun(t, "../../testdata/gosrc/closer_correct.go")
	if !bytes.Equal(got, want) {
		t.Errorf("output\n%s\nwant (correct Go)\n%s", got, want)
	}
	if orig := goRunDir(t, dir); bytes.Equal(orig, want) {
		t.Error("the original program should differ from the correct twin under go run")
	}
	var src string
	for _, l := range res.Lowered {
		src += string(l.Src)
	}
	for _, s := range []string{
		"closed_ bool",
		"if r.closed_ {\n\t\treturn nil\n\t}\n\tr.closed_ = true",
		"func (r mut[Resource]) Drop() {\n\tif !r.closed_ {\n\t\tr.Close()\n\t}\n}",
		"// r.Close() runs when r goes out of scope (//gbc:closer)",
	} {
		if !strings.Contains(src, s) {
			t.Errorf("no %q in\n%s", s, src)
		}
	}
}
