package translate

import (
	"bytes"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTranslateWriteIdempotent (M48 T20): gbc translate -w on copies of
// the suggestion fixtures and of testdata/translate/write/docs (doc
// comments, a directive for another file) adds only //gbc: lines (and
// gofmt's "//" separator), keeps the files gofmt-formatted, makes the
// package translate, changes nothing when run again, and go build still
// accepts the files.
func TestTranslateWriteIdempotent(t *testing.T) {
	root := repoRoot(t)
	var cases []string // a file or a module directory, copied
	for _, n := range []string{"clone", "shared", "stored", "accessors", "unsupported"} {
		cases = append(cases, filepath.Join(root, "testdata", "translate", "suggest", n+".go"))
	}
	cases = append(cases, filepath.Join(root, "testdata", "translate", "write", "docs"))
	for _, c := range cases {
		t.Run(strings.TrimSuffix(filepath.Base(c), ".go"), func(t *testing.T) {
			dir := t.TempDir()
			orig := map[string][]byte{}
			copyIn := func(src string) {
				b, err := os.ReadFile(src)
				if err != nil {
					t.Fatal(err)
				}
				dst := filepath.Join(dir, filepath.Base(src))
				os.WriteFile(dst, b, 0o644)
				orig[dst] = b
			}
			path := dir
			if st, _ := os.Stat(c); st.IsDir() {
				ents, _ := os.ReadDir(c)
				for _, e := range ents {
					copyIn(filepath.Join(c, e.Name()))
				}
			} else {
				copyIn(c)
				path = filepath.Join(dir, filepath.Base(c))
			}

			edited, res, err := WriteDirectives([]string{path}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if len(edited) == 0 {
				t.Fatal("no file edited")
			}
			if !res.OK() {
				t.Fatalf("still fails after -w: %v", res.Errors)
			}
			for f, b := range edited {
				if err := onlyDirectivesAdded(orig[f], b); err != "" {
					t.Errorf("%s: %s", filepath.Base(f), err)
				}
				if fb, err := format.Source(b); err != nil || !bytes.Equal(fb, b) {
					t.Errorf("%s is not gofmt-stable after -w:\n%s", filepath.Base(f), b)
				}
				os.WriteFile(f, b, 0o644)
			}
			again, res, err := WriteDirectives([]string{path}, Options{})
			if err != nil || !res.OK() || len(again) > 0 || len(res.Warnings) > 0 {
				t.Errorf("second -w: err %v, edited %d files, errors %v, warnings %v", err, len(again), res.Errors, res.Warnings)
			}
			if _, err := exec.LookPath("go"); err == nil {
				cmd := exec.Command("go", "build", "-o", os.DevNull, ".")
				if path != dir {
					cmd = exec.Command("go", "build", "-o", os.DevNull, path)
				}
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Errorf("go build after -w: %v\n%s", err, out)
				}
			}
		})
	}
}

var addedLineRe = regexp.MustCompile(`^\s*//(gbc:.*)?$`)

// onlyDirectivesAdded checks that after is before with lines added, each
// a //gbc: directive or a bare "//".
func onlyDirectivesAdded(before, after []byte) string {
	b := strings.Split(string(before), "\n")
	a := strings.Split(string(after), "\n")
	i := 0
	for _, l := range a {
		if i < len(b) && l == b[i] {
			i++
			continue
		}
		if !addedLineRe.MatchString(l) {
			return "changed or added a line that is not a directive: " + l
		}
	}
	if i != len(b) {
		return "removed or changed lines"
	}
	return ""
}

// TestTranslatePin (M48 T21): gbc translate -pin on a copy of
// testdata/translate/write/pinlib writes the inferred modes of the stack
// package's exported functions and methods as //gbc:recv and
// //gbc:param, nothing for unexported functions or by-value parameters;
// the result is gofmt-stable, translates without stale directives, and a
// second run changes nothing.
func TestTranslatePin(t *testing.T) {
	src := filepath.Join(repoRoot(t), "testdata", "translate", "write", "pinlib")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "stack", "stack.go")
	before, _ := os.ReadFile(file)
	edited, res, err := WriteDirectives([]string{dir}, Options{Pin: true})
	if err != nil || !res.OK() {
		t.Fatalf("err %v, errors %v", err, res.Errors)
	}
	if len(edited) != 1 || edited[file] == nil {
		t.Fatalf("edited %v, want only stack/stack.go", keysOf(edited))
	}
	after := edited[file]
	if e := onlyDirectivesAdded(before, after); e != "" {
		t.Fatal(e)
	}
	if fb, err := format.Source(after); err != nil || !bytes.Equal(fb, after) {
		t.Errorf("not gofmt-stable:\n%s", after)
	}
	var got []string
	for _, l := range strings.Split(string(after), "\n") {
		if strings.HasPrefix(l, "//gbc:") || strings.HasPrefix(l, "func ") {
			got = append(got, l)
		}
	}
	want := []string{
		"//gbc:recv mut", "//gbc:param s=ref", "func (st *Stack) Push(s string) { st.items = append(st.items, s) }",
		"//gbc:recv ref", "func (st *Stack) Len() int { return len(st.items) }",
		"//gbc:param xs=view", "func Total(xs []int) int {",
		"//gbc:param m=ref", "func Keys(m map[string]int) int { return len(m) }",
		"//gbc:param xs=mutview", "func Scale(xs []int, n int) {",
		"func helper(xs []int) int { return len(xs) }",
		"//gbc:param xs=view", "func Count(xs []int) int { return helper(xs) }",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("pins:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	os.WriteFile(file, after, 0o644)
	again, res, err := WriteDirectives([]string{dir}, Options{Pin: true})
	if err != nil || !res.OK() || len(again) > 0 || len(res.Warnings) > 0 {
		t.Errorf("second -pin: err %v, edited %v, errors %v, warnings %v", err, keysOf(again), res.Errors, res.Warnings)
	}
}

func keysOf(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
