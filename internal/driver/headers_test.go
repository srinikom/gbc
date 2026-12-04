package driver_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gbc/internal/types"
)

// TestPkgHeaders (M51 T3, T4, docs/design/0041-c-package-tree.md
// decision 2): every package header, public (pkg.h) and private
// (pkg_impl.h), compiles on its own after the runtime declarations (it
// includes what it needs) and defines its package's named types and no
// other package's; a private header defines no exported type.
func TestPkgHeaders(t *testing.T) {
	root := repoRoot(t)
	mods, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "run", "*", "go.mod"))
	progs := []string{filepath.Join(root, "testdata", "run", "generics.go"), filepath.Join(root, "testdata", "run", "std_strings.go")}
	for _, m := range mods {
		progs = append(progs, filepath.Dir(m))
	}
	for _, prog := range progs {
		t.Run(filepath.Base(prog), func(t *testing.T) {
			t.Parallel()
			r := compileFixture([]string{prog}, "", false) // Go fixtures lowered, as gbc build does
			if !r.OK() {
				t.Fatal(r.Diags.String())
			}
			if len(r.Out.Headers) == 0 {
				t.Fatal("no package headers")
			}
			dir := t.TempDir()
			for _, h := range r.Out.Headers {
				p := filepath.Join(dir, filepath.FromSlash(h.Path))
				os.MkdirAll(filepath.Dir(p), 0o755)
				if err := os.WriteFile(p, []byte(h.Src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			mainPath := ""
			if r.Prog.Main != nil {
				mainPath = r.Prog.Main.Src.Pkg.Path
			}
			structRe := regexp.MustCompile(`^struct (T_[A-Za-z0-9_]+) \{`)
			for _, h := range r.Out.Headers {
				path := strings.TrimPrefix(strings.SplitN(h.Src, ":", 2)[0], "/* package ")
				private := strings.HasSuffix(path, " (private)")
				path = strings.TrimSuffix(path, " (private)")
				pre := "T_" + types.PkgPrefix(path)
				if path == mainPath {
					pre = "T_"
				}
				// outside the shared (GBC_DEF_) definitions, only the
				// package's own named types
				shared := 0
				for _, line := range strings.Split(h.Src, "\n") {
					switch {
					case strings.HasPrefix(line, "#ifndef GBC_DEF_"):
						shared++
					case line == "#endif" && shared > 0:
						shared--
					}
					m := structRe.FindStringSubmatch(line)
					if m == nil || shared > 0 {
						continue
					}
					own := strings.HasPrefix(m[1], "T_"+types.PkgPrefix(path))
					if path == mainPath {
						own = !strings.Contains(m[1], "__")
					}
					if !own {
						t.Errorf("%s defines %s, a type of another package", h.Path, m[1])
					}
					// exported types are public (T4)
					if rest := strings.TrimPrefix(m[1], pre); private && own && rest != "" && rest[0] >= 'A' && rest[0] <= 'Z' {
						t.Errorf("%s (private header) defines the exported type %s", h.Path, m[1])
					}
				}
			}
			for i, h := range r.Out.Headers {
				// alone, and twice (include guards)
				src := r.Out.Prelude + "#include \"" + h.Path + "\"\n#include \"" + h.Path + "\"\n"
				c := filepath.Join(dir, "h"+strings.Repeat("x", i)+".c")
				if err := os.WriteFile(c, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				out, err := exec.Command(ccName(), "-std=gnu11", "-fsyntax-only", "-w", "-I"+dir, c).CombinedOutput()
				if err != nil {
					t.Errorf("%s does not compile on its own: %v\n%s", h.Path, err, out)
				}
			}
		})
	}
}

// ccName is the C compiler the tests use ($CC or cc).
func ccName() string {
	if cc := os.Getenv("CC"); cc != "" {
		return cc
	}
	return "cc"
}
