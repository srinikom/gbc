package driver

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestInstancesOnce (M51 T6, docs/design/0041-c-package-tree.md decision
// 4): the helpers of composite types and generic type instances (and the
// zero values map lookups return) are defined once in the link, with
// external linkage, instead of a static copy in every unit that uses
// them; each is in its own file gbc/instances/<id>.c.
func TestInstancesOnce(t *testing.T) {
	if _, err := exec.LookPath("nm"); err != nil {
		t.Skip("no nm")
	}
	root := repoRoot(t)
	// an instance id: a composite's hash, or a generic instance's C name
	instRe := regexp.MustCompile(`^gbc_[a-z]+_(x[0-9a-f]{16}|T_[A-Za-z0-9_]*_u005b[A-Za-z0-9_]*)$`)
	for _, prog := range []string{"pkgs/run/samename", "pkgs/run/generics", "run/maps.go", "run/generics.go"} {
		t.Run(prog, func(t *testing.T) {
			t.Parallel()
			r := CompilePaths([]string{filepath.Join(root, "testdata", prog)})
			if !r.OK() {
				t.Fatal(r.Diags.String())
			}
			files := 0
			for _, f := range r.Out.Files {
				if f.Path == "gbc/runtime/gbc_rt.h" || f.Path == "gbc/program.h" {
					continue // the headers every unit includes (T8)
				}
				if !strings.HasPrefix(f.Path, "gbc/instances/") || !strings.HasSuffix(f.Path, ".c") {
					t.Errorf("unexpected file %s", f.Path)
				}
				files++
			}
			if files == 0 {
				t.Fatal("no instance files")
			}
			exe := filepath.Join(t.TempDir(), "prog")
			if err := BuildBinary(r.Out, exe, BuildOptions{Opt: "-O0"}); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command("nm", exe).Output()
			if err != nil {
				t.Fatal(err)
			}
			count := map[string]int{}
			for _, line := range strings.Split(string(out), "\n") {
				f := strings.Fields(line)
				if len(f) != 3 || !instRe.MatchString(f[2]) {
					continue
				}
				count[f[2]]++
				if f[1] == strings.ToLower(f[1]) {
					t.Errorf("%s has internal linkage (%s): a per-unit copy", f[2], f[1])
				}
			}
			if len(count) == 0 {
				t.Fatal("no instance helpers in the binary")
			}
			for name, n := range count {
				if n != 1 {
					t.Errorf("%s defined %d times", name, n)
				}
			}
			t.Logf("%d instance files, %d instance symbols", files, len(count))
		})
	}
}
