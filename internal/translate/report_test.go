package translate

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTranslateReport (M48 T19): gbc translate's default output, the
// directive report, for every translate input and suggestion fixture,
// against its .report.golden (go test -run TestTranslateReport -update
// rewrites them). The GBC translations stay in .gbc.golden (-emit-gbc).
func TestTranslateReport(t *testing.T) {
	root := repoRoot(t)
	files, _ := filepath.Glob(filepath.Join(root, "testdata", "translate", "*.go"))
	sugg, _ := filepath.Glob(filepath.Join(root, "testdata", "translate", "suggest", "*.go"))
	files = append(files, sugg...)
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			src, _ := os.ReadFile(file)
			res, err := Translate([]string{file}, fixtureOptions(src))
			if err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			res.Report(&b, filepath.Base)
			golden := strings.TrimSuffix(file, ".go") + ".report.golden"
			if *update {
				os.WriteFile(golden, b.Bytes(), 0o644)
			} else if want, err := os.ReadFile(golden); err != nil {
				t.Fatalf("missing %s (run with -update)", golden)
			} else if !bytes.Equal(b.Bytes(), want) {
				t.Errorf("report differs from %s:\n%s", filepath.Base(golden), b.Bytes())
			}
		})
	}
}
