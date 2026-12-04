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
