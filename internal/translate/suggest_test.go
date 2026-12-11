package translate

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// suggestRe finds a diagnostic's directive suggestion (M48 T4): the
// directive and the line it goes above.
var suggestRe = regexp.MustCompile(`add (//gbc:.+?) above (?:(?:type|field) [\w.]+ \()?line (\d+)`)

// TestSuggestionsResolve (M48 T4): every diagnostic of the
// testdata/translate/suggest fixtures carries a directive suggestion;
// putting each suggested directive above its line makes the program
// translate, with no stale directive among them. guards.go's suggestion
// leaves the fields to the programmer and is only checked for its text
// (TestTranslateFail).
func TestSuggestionsResolve(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(t), "testdata", "translate", "suggest", "*.go"))
	if len(files) < 6 {
		t.Fatalf("want the 6 suggestion fixtures, found %d", len(files))
	}
	for _, file := range files {
		if filepath.Base(file) == "guards.go" {
			continue
		}
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			res, err := Translate([]string{file}, Options{})
			if err != nil || res.OK() {
				t.Fatalf("want errors: err %v", err)
			}
			add := map[int]string{}
			for _, d := range res.Errors {
				m := suggestRe.FindStringSubmatch(d.Msg)
				if m == nil {
					t.Fatalf("no directive suggestion in %s", d)
				}
				n, _ := strconv.Atoi(m[2])
				add[n] = m[1]
			}
			src, _ := os.ReadFile(file)
			lines := strings.Split(string(src), "\n")
			var at []int
			for n := range add {
				at = append(at, n)
			}
			sort.Sort(sort.Reverse(sort.IntSlice(at)))
			for _, n := range at {
				line := lines[n-1]
				indent := line[:len(line)-len(strings.TrimLeft(line, "\t"))]
				lines = append(lines[:n-1], append([]string{indent + add[n]}, lines[n-1:]...)...)
			}
			fixed := filepath.Join(t.TempDir(), "main.go")
			if err := os.WriteFile(fixed, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err = Translate([]string{fixed}, Options{})
			if err != nil || !res.OK() || len(res.Warnings) > 0 {
				t.Errorf("with the suggested directives: err %v, errors %v, warnings %v", err, res.Errors, res.Warnings)
			}
		})
	}
}
