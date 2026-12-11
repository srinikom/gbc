package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/translate"
)

// TestCloneSites (M48 T6): testdata/gosrc/clone_sites.go marks four
// statements //gbc:clone. gbc compiles it and prints clone_sites.out;
// go run prints what the fixture's comment says, which differs where a
// copy is written (a class 2 difference the directive acknowledges).
// Without the directives the program is rejected.
func TestCloneSites(t *testing.T) {
	const file = "../../testdata/gosrc/clone_sites.go"
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	section := func(head string) []byte {
		var b bytes.Buffer
		in := false
		for _, l := range strings.Split(string(src), "\n") {
			switch {
			case l == "// "+head:
				in = true
			case in && l == "//" && b.Len() == 0:
			case in && strings.HasPrefix(l, "//\t"):
				b.WriteString(strings.TrimPrefix(l, "//\t") + "\n")
			case in:
				return b.Bytes()
			}
		}
		return b.Bytes()
	}
	res := Compile([]string{file}, Options{})
	got := buildRun(t, res)
	want, _ := os.ReadFile(strings.TrimSuffix(file, ".go") + ".out")
	if !bytes.Equal(got, want) || !bytes.Equal(got, section("gbc prints (clone_sites.out):")) {
		t.Errorf("gbc printed\n%s\nwant\n%s", got, want)
	}
	if g, w := goRun(t, file), section("go run prints:"); !bytes.Equal(g, w) {
		t.Errorf("go run printed\n%s\nthe fixture documents\n%s", g, w)
	}
	// acknowledged in the source: no -clone warning (the flag warns)
	tr, err := translate.Translate([]string{file}, translate.Options{})
	if err != nil || !tr.OK() || len(tr.Warnings) > 0 {
		t.Errorf("translate: err %v, errors %v, warnings %v", err, tr.Errors, tr.Warnings)
	}

	dir := t.TempDir()
	plain := filepath.Join(dir, "main.go")
	if err := os.WriteFile(plain, bytes.ReplaceAll(src, []byte("\t//gbc:clone\n"), nil), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := Compile([]string{plain}, Options{}); res.OK() {
		t.Error("compiled without the directives")
	}
}

// TestCloneFields (M97 T1): testdata/gosrc/clone_fields.go marks a
// field, a type and a field //gbc:clone (docs/design/0073-borrowing-
// struct-shapes.md decisions 1 (A) and 2); gbc prints clone_fields.out
// and go run what the file's comment documents (the class 2 difference:
// writes after the store, an append into a stored sub-slice's spare
// capacity). -explain lists one note per marked field; without the
// directives the program is rejected.
func TestCloneFields(t *testing.T) {
	const file = "../../testdata/gosrc/clone_fields.go"
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	section := func(head string) string {
		_, rest, _ := strings.Cut(string(src), "// "+head+"\n//\n")
		var b strings.Builder
		for _, l := range strings.Split(rest, "\n") {
			if !strings.HasPrefix(l, "//\t") {
				break
			}
			b.WriteString(strings.TrimPrefix(l, "//\t") + "\n")
		}
		return b.String()
	}
	got := buildRun(t, Compile([]string{file}, Options{}))
	want, _ := os.ReadFile(strings.TrimSuffix(file, ".go") + ".out")
	if !bytes.Equal(got, want) || string(got) != section("gbc prints (clone_fields.out):") {
		t.Errorf("gbc printed\n%s\nwant\n%s", got, want)
	}
	if g, w := goRun(t, file), section("go run prints:"); string(g) != w {
		t.Errorf("go run printed\n%s\nthe fixture documents\n%s", g, w)
	}
	r := Compile([]string{file}, Options{Lang: "go", Check: true, Explain: true})
	var notes []string
	for _, d := range r.Divergences {
		notes = append(notes, d.Msg)
	}
	if len(notes) != 3 || !strings.Contains(notes[1], "Line.Token owns a copy of each slice stored into it (1 store)") {
		t.Errorf("-explain notes:\n%s", strings.Join(notes, "\n"))
	}
	plain := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(plain, bytes.ReplaceAll(src, []byte("//gbc:clone\n"), nil), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := Compile([]string{plain}, Options{}); res.OK() {
		t.Error("compiled without the directives")
	}
}

// TestTakeSites (M48 T7): testdata/gosrc/take_sites.go moves fields and
// elements out with //gbc:take and clears them in Go: the moved-out
// places are zero in both builds, so gbc prints what go run prints.
// Without the directives the moves are rejected.
func TestTakeSites(t *testing.T) {
	const file = "../../testdata/gosrc/take_sites.go"
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := buildRun(t, Compile([]string{file}, Options{})), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
	}
	plain := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(plain, bytes.ReplaceAll(src, []byte("//gbc:take\n"), nil), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Compile([]string{plain}, Options{})
	if s := res.Diags.String(); res.OK() || strings.Count(s, "cannot move out of") != 3 {
		t.Errorf("without the directives:\n%s", s)
	}
}

// TestMoveSites (M53 T2, P1): testdata/gosrc/move_sites.go moves values
// at //gbc:move statements and prints what go run prints; the
// directives are not reported stale.
func TestMoveSites(t *testing.T) {
	const file = "../../testdata/gosrc/move_sites.go"
	res := Compile([]string{file}, Options{})
	if s := res.Diags.String(); strings.Contains(s, "stale") {
		t.Errorf("stale directives reported:\n%s", s)
	}
	if got, want := buildRun(t, res), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
	}
}

// TestSplitInference (M53 T2, P2): testdata/gosrc/split_sites.go writes
// through sub-slices and adjacent halves (in loops, in goroutines, with a
// bound reading the slice) without directives and prints what go run
// prints.
func TestSplitInference(t *testing.T) {
	const file = "../../testdata/gosrc/split_sites.go"
	res := Compile([]string{file}, Options{})
	if got, want := buildRun(t, res), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
	}
}

// TestDropSites (M53 T2, P3): testdata/gosrc/drop_sites.go's //gbc:drop
// method runs at the end of scope, on an early return and while a panic
// unwinds (drop_sites.out; go run prints the same without the "drop"
// lines), and -explain lists it as a divergence.
func TestDropSites(t *testing.T) {
	const file = "../../testdata/gosrc/drop_sites.go"
	want, err := os.ReadFile("../../testdata/gosrc/drop_sites.out")
	if err != nil {
		t.Fatal(err)
	}
	res := Compile([]string{file}, Options{})
	if got := buildRun(t, res); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\nwant\n%s", got, want)
	}
	var goLines []string
	for _, l := range strings.SplitAfter(string(want), "\n") {
		if !strings.HasPrefix(l, "drop ") {
			goLines = append(goLines, l)
		}
	}
	if got := goRun(t, file); string(got) != strings.Join(goLines, "") {
		t.Errorf("go run printed\n%s\nwant drop_sites.out without the drop lines", got)
	}
}

// TestSharedVars (M53 T2, P5): testdata/gosrc/shared_vars.go shares a
// map and a slice among local variables with //gbc:shared on the
// declaration and prints what go run prints.
func TestSharedVars(t *testing.T) {
	const file = "../../testdata/gosrc/shared_vars.go"
	res := Compile([]string{file}, Options{})
	if got, want := buildRun(t, res), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
	}
}
