package driver_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// TestBuildJobsIdentical: GBC_JOBS=1 and GBC_JOBS=8 builds of every run
// fixture are byte-identical binaries (-O0 to keep the test fast; gcc
// runs with relative file names, so builds are reproducible).
func TestBuildJobsIdentical(t *testing.T) {
	root := repoRoot(t)
	files, _ := filepath.Glob(filepath.Join(root, "testdata", "run", "*.go"))
	dirs, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "run", "*", "go.mod"))
	for _, d := range dirs {
		files = append(files, filepath.Dir(d))
	}
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, target := range files {
		target := target
		t.Run(strings.TrimSuffix(filepath.Base(target), ".go"), func(t *testing.T) {
			t.Parallel()
			res := compileFixture([]string{target}, "", false) // Go fixtures lowered, as gbc build does
			if !res.OK() {
				t.Fatalf("compile errors:\n%s", res.Diags.String())
			}
			dir := t.TempDir()
			var bins [2][]byte
			for i, jobs := range []int{1, 8} {
				exe := filepath.Join(dir, "prog")
				if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{Opt: "-O0", LeakCheck: true, Jobs: jobs}); err != nil {
					t.Fatal(err)
				}
				bins[i], _ = os.ReadFile(exe)
			}
			if !bytes.Equal(bins[0], bins[1]) {
				t.Errorf("GBC_JOBS=1 and GBC_JOBS=8 builds differ (%d vs %d bytes)", len(bins[0]), len(bins[1]))
			}
		})
	}
}
