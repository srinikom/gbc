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

// TestCloneFieldSuggestions (M97 T2, docs/design/0073-borrowing-
// struct-shapes.md decision 3): the B1-B4 repros of
// testdata/translate/suggest/clone_b*.go each get one directive, the
// field //gbc:clone; with it written by gbc translate -w each prints what
// go run prints, and a second translation asks for nothing. B2 with
// //gbc:clone above the store only (testdata/gosrc/clone_store_site.go)
// prints go run's output too, and B4 under -clone prints it with one
// -clone warning, at its one store.
func TestCloneFieldSuggestions(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/translate/suggest/clone_b*.go")
	if len(files) != 4 {
		t.Fatalf("want 4 fixtures, found %d", len(files))
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			tmp := filepath.Join(t.TempDir(), "main.go")
			if err := os.WriteFile(tmp, src, 0o644); err != nil {
				t.Fatal(err)
			}
			edited, _, err := translate.WriteDirectives([]string{tmp}, translate.Options{})
			if err != nil || len(edited) != 1 {
				t.Fatalf("translate -w: err %v, %d files edited", err, len(edited))
			}
			fixed := edited[tmp]
			if n := bytes.Count(fixed, []byte("//gbc:clone")) - bytes.Count(src, []byte("//gbc:clone")); n != 1 {
				t.Errorf("translate -w added %d //gbc:clone, want 1:\n%s", n, fixed)
			}
			if err := os.WriteFile(tmp, fixed, 0o644); err != nil {
				t.Fatal(err)
			}
			if tr, err := translate.Translate([]string{tmp}, translate.Options{}); err != nil || !tr.OK() || len(tr.Warnings) > 0 {
				t.Fatalf("second translation: err %v, errors %v, warnings %v", err, tr.Errors, tr.Warnings)
			}
			if got, want := buildRun(t, Compile([]string{tmp}, Options{})), goRun(t, file); !bytes.Equal(got, want) {
				t.Errorf("gbc printed %q, go run %q", got, want)
			}
		})
	}
	// B4 with -clone: the store is copied, with its warning
	const b4 = "../../testdata/translate/suggest/clone_b4.go"
	r := Compile([]string{b4}, Options{Translate: translate.Options{Clone: true}})
	var warns []string
	for _, w := range r.Warnings {
		warns = append(warns, FormatWarning(w))
	}
	if got := buildRun(t, r); string(got) != "2\n" || len(warns) != 1 || !strings.Contains(warns[0], "-clone: toks[1:] is copied here") {
		t.Errorf("B4 with -clone: printed %q, warnings %q", got, warns)
	}
	const store = "../../testdata/gosrc/clone_store_site.go"
	if got, want := buildRun(t, Compile([]string{store}, Options{})), goRun(t, store); !bytes.Equal(got, want) || string(got) != "2\n" {
		t.Errorf("store site: gbc printed %q, go run %q", got, want)
	}
}

// TestCloneFieldHint (M97 T2): testdata/gosrc/hintsclone/app's
// dependency example.com/text stores sub-slices in Node.Literal; the
// app's gbc.hints marks it "field Node.Literal //gbc:clone" and the
// program prints what go run prints. Without the hints file the error
// names the gbc.hints line to add.
func TestCloneFieldHint(t *testing.T) {
	const fixture = "../../testdata/gosrc/hintsclone"
	app := fixture + "/app"
	res := Compile([]string{app}, Options{Cache: "off"})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, app); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}
	dir := copyTree(t, fixture)
	os.Remove(filepath.Join(dir, "app", "gbc.hints"))
	r := Compile([]string{filepath.Join(dir, "app")}, Options{Cache: "off"})
	const want = `example.com/text@v0.1.0/text.go:13:28: error[translate]: cannot translate: Node borrows and cannot be used as a type here (add "field Node.Literal //gbc:clone" to gbc.hints under example.com/text@v0.1.0 (gbc translate -hints) to own copies of the slices stored into it`
	if r.OK() || !strings.Contains(r.Diags.String(), want) {
		t.Errorf("without the hints:\n%s\nwant %q", r.Diags.String(), want)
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
