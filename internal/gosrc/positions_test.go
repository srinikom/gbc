package gosrc

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	gotoken "go/token"

	"gbc/internal/diag"
	"gbc/internal/translate"
)

var cannotRe = regexp.MustCompile(`// CANNOT "((?:[^"\\]|\\.)*)"`)

// fixtureFlags reads a fixture's "// flags: -clone -rc" line.
func fixtureFlags(src []byte) translate.Options {
	var o translate.Options
	for _, line := range strings.Split(string(src), "\n") {
		if f, ok := strings.CutPrefix(line, "// flags:"); ok {
			for _, w := range strings.Fields(f) {
				o.Clone = o.Clone || w == "-clone"
				o.RC = o.RC || w == "-rc"
				o.Strict = o.Strict || w == "-strict"
			}
		}
	}
	return o
}

// TestGoSourceDiagPositions (M47 T6) compiles Go programs GBC rejects
// through the Go-source path: every translate fail fixture and every
// testdata/gosrc/fail program (a file or a module directory). Each line
// marked `// CANNOT "substring"` must get a diagnostic containing it, at
// that line of that Go file, and no other line may get one.
func TestGoSourceDiagPositions(t *testing.T) {
	inputs, _ := filepath.Glob("../../testdata/translate/fail/*.go")
	more, _ := filepath.Glob("../../testdata/gosrc/fail/*")
	inputs = append(inputs, more...)
	if len(more) == 0 {
		t.Fatal("no gosrc fail fixtures")
	}
	for _, in := range inputs {
		t.Run(strings.TrimPrefix(in, "../../testdata/"), func(t *testing.T) {
			t.Parallel()
			type key struct {
				file string
				line int
			}
			want := map[key][]string{}
			var opts translate.Options
			err := filepath.WalkDir(in, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
					return err
				}
				src, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				if p == in || filepath.Base(p) == "main.go" {
					opts = fixtureFlags(src)
				}
				abs, _ := filepath.Abs(p)
				for i, line := range strings.Split(string(src), "\n") {
					for _, m := range cannotRe.FindAllStringSubmatch(line, -1) {
						s, _ := strconv.Unquote(`"` + m[1] + `"`)
						want[key{abs, i + 1}] = append(want[key{abs, i + 1}], s)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(want) == 0 {
				t.Fatal("no CANNOT annotations")
			}
			res := Compile([]string{in}, Options{Lang: "go", Translate: opts})
			if res.OK() {
				t.Fatal("compiled; want errors")
			}
			got := map[key][]string{}
			for _, d := range res.Diags.Items {
				abs, _ := filepath.Abs(d.Pos.Filename)
				got[key{abs, d.Pos.Line}] = append(got[key{abs, d.Pos.Line}], d.Msg)
			}
			for k, subs := range want {
				for _, s := range subs {
					found := false
					for _, m := range got[k] {
						found = found || strings.Contains(m, s)
					}
					if !found {
						t.Errorf("%s:%d: no diagnostic containing %q (got %q)", filepath.Base(k.file), k.line, s, got[k])
					}
				}
			}
			for k, ms := range got {
				if want[k] == nil {
					t.Errorf("unexpected diagnostic at %s:%d: %s", k.file, k.line, strings.Join(ms, "; "))
				}
			}
		})
	}
}

// TestToGoPositions (M47 T6): diagnostics of the compilation of lowered
// files move to Go positions; text the translator inserted maps to where
// it was inserted (the start of the argument it borrows); other files
// keep their positions.
func TestToGoPositions(t *testing.T) {
	in := translateDir + "basics.go"
	tr, err := translate.Translate([]string{in}, translate.Options{})
	if err != nil || !tr.OK() {
		t.Fatalf("translate: %v %v", err, tr.Errors)
	}
	l := tr.Lowered[0]
	goSrc, _ := os.ReadFile(in)
	off := strings.Index(string(l.Src), "(&") // an inserted borrow
	if off < 0 {
		t.Fatal("no inserted borrow in basics.go")
	}
	off++ // at "&"
	if g, ins := l.GoOffset(off); !ins || goSrc[g] == '&' {
		t.Fatalf("& at %d is not inserted text (maps to %d, %v)", off, g, ins)
	}
	ds := diag.NewList(nil)
	ds.Add(position(in, l.Src, off), "borrow", "inserted")
	d := ds.Add(position(in, l.Src, off+1), "borrow", "copied")
	d.Notes = append(d.Notes, diag.Note{Pos: gotoken.Position{Filename: "other.go", Offset: 5, Line: 3, Column: 4}, Msg: "elsewhere"})
	toGoPositions(ds, tr.Lowered)
	goOff, _ := l.GoOffset(off + 1)
	want := position(in, goSrc, goOff)
	for _, it := range ds.Items {
		if it.Pos != want {
			t.Errorf("%s: at %v, want %v", it.Msg, it.Pos, want)
		}
	}
	if n := ds.Items[1].Notes[0].Pos; n.Line != 3 || n.Column != 4 || n.Offset != 5 {
		t.Errorf("note in another file moved to %v", n)
	}
}

// position is the token.Position of byte off of src in file.
func position(file string, src []byte, off int) gotoken.Position {
	line := strings.Count(string(src[:off]), "\n") + 1
	col := off - strings.LastIndex(string(src[:off]), "\n")
	return gotoken.Position{Filename: file, Offset: off, Line: line, Column: col}
}

// TestExplain (M47 T14): the same error with and without -explain. The
// error line is identical; only -explain adds notes, with the GBC form
// of the Go line and the inferred signature of the enclosing function.
func TestExplain(t *testing.T) {
	in := "../../testdata/gosrc/explain/main.go"
	plain := Compile([]string{in}, Options{Check: true})
	explained := Compile([]string{in}, Options{Check: true, Explain: true})
	if plain.OK() || explained.OK() || len(plain.Diags.Items) != 1 || len(explained.Diags.Items) != 1 {
		t.Fatalf("want one error each:\n%s\n---\n%s", plain.Diags.String(), explained.Diags.String())
	}
	p, e := plain.Diags.Items[0], explained.Diags.Items[0]
	if p.Pos != e.Pos || p.Msg != e.Msg || p.Category != e.Category {
		t.Errorf("errors differ:\n%s\n%s", p.String(), e.String())
	}
	if p.Pos.Line != 13 || !strings.Contains(p.Msg, "a is used after it was moved (at line 11)") {
		t.Errorf("error: %s", p.String())
	}
	if len(p.Notes) != 0 {
		t.Errorf("notes without -explain: %v", p.Notes)
	}
	var notes []string
	for _, n := range e.Notes {
		if n.Pos != e.Pos {
			t.Errorf("note at %v, want the error's position", n.Pos)
		}
		notes = append(notes, n.Msg)
	}
	want := []string{"in GBC: return a", "inferred: func twoNames(s ref[string]) []int"}
	if strings.Join(notes, "\n") != strings.Join(want, "\n") {
		t.Errorf("notes:\n%s\nwant:\n%s", strings.Join(notes, "\n"), strings.Join(want, "\n"))
	}
}
