package translate

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestBottomUp (M49 T3): every module fixture (0031) translates
// identically when its packages are analysed bottom-up, one at a time
// reading their imports' summaries, and with the whole-program
// analysis: the same lowered files byte for byte, the same summaries,
// and for the fail fixtures the same errors.
func TestBottomUp(t *testing.T) {
	dirs := bottomUpDirs()
	multi := 0
	for _, d := range dirs {
		opts := fixtureOptions(rootHeader(d))
		whole, err := Translate([]string{d}, opts)
		bu, err2 := BottomUp([]string{d}, opts)
		name := strings.TrimPrefix(d, "../../testdata/")
		if err != nil || err2 != nil {
			if (err == nil) != (err2 == nil) {
				t.Errorf("%s: whole %v, bottom-up %v", name, err, err2)
			}
			continue
		}
		if got, want := diagSet(bu.Errors), diagSet(whole.Errors); got != want {
			t.Errorf("%s: errors bottom-up:\n%s\nwhole program:\n%s", name, got, want)
			continue
		}
		if len(whole.Errors) > 0 {
			continue
		}
		if len(bu.Lowered) != len(whole.Lowered) {
			t.Errorf("%s: %d lowered files bottom-up, %d whole", name, len(bu.Lowered), len(whole.Lowered))
			continue
		}
		byGo := map[string][]byte{}
		for _, l := range whole.Lowered {
			byGo[l.GoFile] = l.Src
		}
		for _, l := range bu.Lowered {
			if !bytes.Equal(l.Src, byGo[l.GoFile]) {
				t.Errorf("%s: %s differs bottom-up:\n%s\nwhole program:\n%s", name, l.GoFile, l.Src, byGo[l.GoFile])
			}
		}
		if len(bu.Summaries) != len(whole.Summaries) {
			t.Errorf("%s: %d summaries bottom-up, %d whole", name, len(bu.Summaries), len(whole.Summaries))
		}
		for i := range bu.Summaries {
			if i < len(whole.Summaries) {
				a, _ := bu.Summaries[i].Encode()
				b, _ := whole.Summaries[i].Encode()
				if !bytes.Equal(a, b) {
					t.Errorf("%s: summary of %s differs:\n%s\n%s", name, bu.Summaries[i].Package, a, b)
				}
			}
		}
		if len(bu.Summaries) > 1 {
			multi++
		}
	}
	if multi < 5 {
		t.Errorf("only %d multi-package fixtures compared", multi)
	}
}

func diagSet(ds []Diag) string {
	var xs []string
	for _, d := range ds {
		xs = append(xs, filepath.Base(d.Pos.Filename)+":"+strconv.Itoa(d.Pos.Line)+": "+d.Msg)
	}
	sort.Strings(xs)
	return strings.Join(xs, "\n")
}

// TestBottomUpReadsSummaries: an importer's analysis takes the imports'
// modes from their summaries. With text.Twice's summary saying s=own
// instead of ref, main's lowered call passes the string by value. A
// summary the import's analysis does not reproduce (the signature
// alone changed) is reported.
func TestBottomUpReadsSummaries(t *testing.T) {
	const d = "../../testdata/translate/mod/funcvals"
	opts := fixtureOptions(rootHeader(d))
	whole, err := Translate([]string{d}, opts)
	if err != nil || !whole.OK() {
		t.Fatal(err, whole.Errors)
	}
	sums := map[string]*Summary{}
	for _, s := range whole.Summaries {
		for i, f := range s.Funcs {
			if f.Key == "Twice" {
				if strings.Join(f.Modes, " ") != "s=ref" {
					t.Fatalf("Twice modes %v", f.Modes)
				}
				s.Funcs[i].Modes = []string{"s=own"}
				s.Funcs[i].Params = []string{"own"}
				s.Funcs[i].Sig = "Twice(s string) string"
			}
		}
		s.Encode()
		sums[s.Package] = s
	}
	main := func(r *Result) string {
		for _, l := range r.Lowered {
			if filepath.Base(l.GoFile) == "main.go" {
				return string(l.Src)
			}
		}
		return ""
	}
	if !strings.Contains(main(whole), `text.Twice(&"ab")`) && !strings.Contains(main(whole), `text.Twice(&`) {
		t.Fatalf("whole-program main.go does not borrow:\n%s", main(whole))
	}
	opts.imports = sums
	r, err := Translate([]string{d}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK() || !strings.Contains(main(r), "text.Twice(") {
		t.Fatalf("errors %v:\n%s", r.Errors, main(r))
	}
	if strings.Contains(main(r), "text.Twice(&") {
		t.Errorf("the tampered summary was not read:\n%s", main(r))
	}
	for _, s := range sums {
		for i, f := range s.Funcs {
			if f.Key == "Twice" {
				s.Funcs[i].Modes = []string{"s=ref"}
			}
		}
		s.Encode()
	}
	r, err = Translate([]string{d}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Msg, "changes package example.com/funcvals/text's summary (Twice: Twice(s ref[string]) string, was Twice(s string) string)") {
		t.Errorf("a summary the import does not reproduce: %v", r.Errors)
	}
}

// bottomUpDirs are the module fixtures (run and fail) and the Go-source
// build fixtures: gbc-tagged files, twins, directives, module
// dependencies (each a directory with a main package).
func bottomUpDirs() []string {
	all, _ := filepath.Glob("../../testdata/translate/mod/*")
	fails, _ := filepath.Glob("../../testdata/translate/mod/fail/*")
	var dirs []string
	for _, d := range append(all, fails...) {
		if !strings.HasSuffix(d, ".golden") && filepath.Base(d) != "fail" {
			dirs = append(dirs, d)
		}
	}
	gosrc, _ := filepath.Glob("../../testdata/gosrc/*")
	for _, d := range gosrc {
		for _, sub := range []string{d, filepath.Join(d, "app")} {
			if st, err := os.Stat(filepath.Join(sub, "main.go")); err == nil && !st.IsDir() {
				dirs = append(dirs, sub)
				break
			}
		}
	}
	return dirs
}

// TestBottomUpJobs (M49 T8): analysing independent packages in parallel
// gives the same result as one at a time: lowered files, summaries,
// diagnostics in order and the -x trace, with and without a cache.
func TestBottomUpJobs(t *testing.T) {
	render := func(r *Result, trace []string) string {
		var b strings.Builder
		for _, l := range r.Lowered {
			b.WriteString(l.GoFile + "\n" + string(l.Src))
		}
		for _, s := range r.Summaries {
			e, _ := s.Encode()
			b.Write(e)
		}
		for _, ds := range [][]Diag{r.Errors, r.Warnings, r.Divergences} {
			for _, d := range ds {
				b.WriteString(d.Pos.String() + " " + d.Msg + "\n")
			}
		}
		b.WriteString(strings.Join(r.Analysed, " ") + "\n" + strings.Join(trace, "\n"))
		return b.String()
	}
	n := 0
	for _, d := range bottomUpDirs() {
		base := fixtureOptions(rootHeader(d))
		var outs [2]string
		for k, jobs := range []int{1, 8} {
			var trace []string
			o := base
			o.Jobs, o.Trace = jobs, func(s string) { trace = append(trace, s) }
			r, err := BottomUp([]string{d}, o)
			if err != nil {
				outs[k] = "error " + err.Error()
				continue
			}
			// and with a cache whose package entries are gone but whose
			// last summaries are kept: every package analysed bottom-up
			c := MemCache{}
			o.Cache, o.ToolID = c, "test"
			BottomUp([]string{d}, o) // seeds
			for key := range c {
				if strings.HasPrefix(key, "pkg-") {
					delete(c, key)
				}
			}
			w, err := BottomUp([]string{d}, o)
			if err != nil {
				outs[k] = "error " + err.Error()
				continue
			}
			outs[k] = render(r, trace) + "\n--- warm\n" + render(w, nil)
		}
		if outs[0] != outs[1] {
			t.Errorf("%s: -jobs 1 and 8 differ:\n%s\n---\n%s", d, outs[0], outs[1])
		}
		n++
	}
	if n < 20 {
		t.Errorf("only %d fixtures", n)
	}
}
