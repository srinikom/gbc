package translate

import (
	"gbc/internal/directive"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTranslateHints (M50 T7): gbc translate -hints on a copy of
// testdata/gosrc/hints without its gbc.hints writes the entry the
// dependency needs (type Counter //gbc:shared under
// example.com/counter@v0.1.0); the package then translates, a second
// run adds nothing, and -w never edits the dependency's files.
func TestTranslateHints(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(repoRoot(t), "testdata", "gosrc", "hints"))); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(dir, "app")
	hints := filepath.Join(app, "gbc.hints")
	os.Remove(hints)

	edited, res, err := WriteDirectives([]string{app}, Options{})
	if err != nil || len(edited) != 0 || res.OK() {
		t.Fatalf("-w on a dependency's error: err %v, edited %v, ok %v", err, keysOf(edited), res.OK())
	}
	if len(res.Errors) == 0 || res.Errors[0].Fix.Section != "example.com/counter@v0.1.0" || res.Errors[0].Fix.Hint != "type Counter" {
		t.Fatalf("fix: %+v", res.Errors)
	}

	file, content, res, err := WriteHints([]string{app}, Options{})
	if err != nil || content == nil || !res.OK() {
		t.Fatalf("-hints: err %v, content %q, errors %v", err, content, res.Errors)
	}
	if abs, _ := filepath.Abs(hints); file != abs && file != hints {
		t.Errorf("file %s, want %s", file, hints)
	}
	if !strings.Contains(string(content), "\nexample.com/counter@v0.1.0\n\ttype Counter\t//gbc:shared\n") {
		t.Errorf("gbc.hints:\n%s", content)
	}
	os.WriteFile(hints, content, 0o644)
	if _, again, res, err := WriteHints([]string{app}, Options{}); err != nil || again != nil || !res.OK() {
		t.Errorf("second -hints: err %v, content %q", err, again)
	}
	if r, err := Translate([]string{app}, Options{}); err != nil || !r.OK() {
		t.Errorf("translate with the written hints: %v %v", err, r.Errors)
	}
}

// TestAddHint: entries go at the end of their section, new sections at
// the end of the file, and an entry already present (spacing aside) is
// not added again.
func TestAddHint(t *testing.T) {
	src := "# mine\nexample.com/a@v1.0.0\n\ttype T //gbc:shared\n\n# b's\nexample.com/b@v2.0.0\n\tfunc F //gbc:param x=own\n"
	got := string(addHint([]byte(src), "example.com/a@v1.0.0", "field T.p", "//gbc:weak"))
	want := "# mine\nexample.com/a@v1.0.0\n\ttype T //gbc:shared\n\tfield T.p\t//gbc:weak\n\n# b's\nexample.com/b@v2.0.0\n\tfunc F //gbc:param x=own\n"
	if got != want {
		t.Errorf("into a section:\n%s\nwant\n%s", got, want)
	}
	got = string(addHint([]byte(src), "example.com/c@v0.1.0", "type U", "//gbc:shared"))
	if want := src + "\nexample.com/c@v0.1.0\n\ttype U\t//gbc:shared\n"; got != want {
		t.Errorf("new section:\n%s\nwant\n%s", got, want)
	}
	if got := string(addHint([]byte(src), "example.com/a@v1.0.0", "type T", "//gbc:shared")); got != src {
		t.Errorf("duplicate added:\n%s", got)
	}
	if _, errs := directive.ParseHints("gbc.hints", addHint(nil, "example.com/c@v0.1.0", "type U", "//gbc:shared")); len(errs) > 0 {
		t.Errorf("a new file does not parse: %v", errs)
	}
}
