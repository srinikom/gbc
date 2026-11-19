package translate

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// Module fixtures (docs/design/0031-translate-modules.md): each
// testdata/translate/mod/NAME/ is a Go module (go.mod, root package at the
// module root, directives in NAME/main.go or the root's first file). Its
// translation must equal the golden tree NAME.gbc.golden/ (regenerate
// with -update and review the diff), be identical when translated again,
// build with gbc, run leak-free and print what go run prints.

func modFixtures(t *testing.T, sub string) []string {
	mods, _ := filepath.Glob(filepath.Join(repoRoot(t), "testdata", "translate", sub, "*", "go.mod"))
	var dirs []string
	for _, m := range mods {
		if d := filepath.Dir(m); !strings.HasSuffix(d, ".gbc.golden") {
			dirs = append(dirs, d)
		}
	}
	sort.Strings(dirs)
	return dirs
}

// rootHeader returns the source holding a fixture's directives.
func rootHeader(dir string) []byte {
	if b, err := os.ReadFile(filepath.Join(dir, "main.go")); err == nil {
		return b
	}
	if fs := goFilesIn(dir); len(fs) > 0 {
		b, _ := os.ReadFile(fs[0])
		return b
	}
	return nil
}

// writeTree writes translated files (module-relative names) below dir.
func writeTree(t *testing.T, dir string, files map[string][]byte) {
	for n, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// readTree reads every file below dir, keyed by slash-separated relative
// path.
func readTree(dir string) map[string][]byte {
	out := map[string][]byte{}
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			b, _ := os.ReadFile(p)
			out[filepath.ToSlash(rel)] = b
		}
		return nil
	})
	return out
}

func sameTree(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for n, x := range a {
		if y, ok := b[n]; !ok || !bytes.Equal(x, y) {
			return false
		}
	}
	return true
}

func TestTranslateModules(t *testing.T) {
	dirs := modFixtures(t, "mod")
	if len(dirs) == 0 {
		t.Fatal("no module fixtures")
	}
	for _, dir := range dirs {
		dir := dir
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			src := rootHeader(dir)
			res, err := Translate([]string{dir}, fixtureOptions(src))
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK() {
				t.Fatalf("translation failed:\n%s", diagList(res.Errors))
			}
			if res.Packages < 2 {
				t.Fatalf("translated %d package(s); a module fixture needs several", res.Packages)
			}
			again, err := Translate([]string{dir}, fixtureOptions(src))
			if err != nil || !sameTree(again.Files, res.Files) {
				t.Errorf("a second translation differs (err %v)", err)
			}
			golden := dir + ".gbc.golden"
			if *update {
				os.RemoveAll(golden)
				writeTree(t, golden, res.Files)
			} else if want := readTree(golden); len(want) == 0 {
				t.Fatalf("missing %s (run with -update)", golden)
			} else if !sameTree(res.Files, want) {
				var names []string
				for n := range res.Files {
					names = append(names, n)
				}
				sort.Strings(names)
				var b strings.Builder
				for _, n := range names {
					if !bytes.Equal(res.Files[n], want[n]) {
						b.WriteString("--- " + n + " ---\n" + string(res.Files[n]))
					}
				}
				t.Errorf("translation differs from %s:\n%s", filepath.Base(golden), b.String())
			}
			// no exported name is added to any package (0031 decision 6)
			inNames := map[string]map[string]bool{}
			for n, b := range readTree(dir) {
				if strings.HasSuffix(n, ".go") {
					exportedNames(t, n, b, inNames)
				}
			}
			outNames := map[string]map[string]bool{}
			for n, b := range res.Files {
				if strings.HasSuffix(n, ".go") {
					exportedNames(t, n, b, outNames)
				}
			}
			for pkg, names := range outNames {
				for name := range names {
					if !inNames[pkg][name] {
						t.Errorf("translation adds exported name %s to package %q", name, pkg)
					}
				}
			}
			if testing.Short() {
				return
			}
			args, stdin := fixtureInput(t, src)
			got, code := runGBCModule(t, res.Files, args, stdin)
			want, wcode := runGoModule(t, dir, args, stdin)
			if got != want || code != wcode {
				t.Errorf("output differs (gbc exit %d, go exit %d)\n--- gbc ---\n%s\n--- go ---\n%s", code, wcode, got, want)
			}
			// "// single: FILE": the same program as one package; its
			// translation must print what the module's translation prints
			if m := regexp.MustCompile(`(?m)^// single: (.*)$`).FindSubmatch(src); m != nil {
				file := filepath.Join(dir, string(m[1]))
				ssrc, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				sres, err := Translate([]string{file}, fixtureOptions(ssrc))
				if err != nil || !sres.OK() {
					t.Fatalf("single-package translation of %s failed: %v", file, err)
				}
				sgot, scode := runGBC(t, sres.Files, args, stdin)
				if sgot != got || scode != code {
					t.Errorf("module and single-package translations differ (exit %d, %d)\n--- module ---\n%s\n--- single ---\n%s", code, scode, got, sgot)
				}
			}
		})
	}
}

// runGBCModule builds a translated module with gbc (leak check on;
// GBC_SANITIZE=1 adds ASan/UBSan) and runs it.
func runGBCModule(t *testing.T, files map[string][]byte, args []string, stdin []byte) (string, int) {
	dir := t.TempDir()
	writeTree(t, dir, files)
	res := driver.CompilePaths([]string{dir})
	if !res.OK() {
		t.Fatalf("translated module does not compile:\n%s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: os.Getenv("GBC_SANITIZE") == "1"}); err != nil {
		t.Fatal(err)
	}
	return run(t, exec.Command(exe, args...), stdin)
}

// runGoModule builds and runs the original Go module.
func runGoModule(t *testing.T, dir string, args []string, stdin []byte) (string, int) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not found")
	}
	exe := filepath.Join(t.TempDir(), "goprog")
	b := exec.Command(goBin, "build", "-o", exe, ".")
	b.Dir = dir
	if out, err := b.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return run(t, exec.Command(exe, args...), stdin)
}

// TestTranslateModulesFail: modules the translator must reject
// (testdata/translate/mod/fail/NAME/), with `// CANNOT "substring"` on
// each line, in any package, that must get a diagnostic.
func TestTranslateModulesFail(t *testing.T) {
	dirs := modFixtures(t, filepath.Join("mod", "fail"))
	if len(dirs) == 0 {
		t.Fatal("no module fail fixtures")
	}
	type key struct {
		file string
		line int
	}
	for _, dir := range dirs {
		dir := dir
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			want := map[key][]string{}
			filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
				if err != nil || !strings.HasSuffix(p, ".go") {
					return nil
				}
				src, _ := os.ReadFile(p)
				abs, _ := filepath.Abs(p)
				for i, line := range strings.Split(string(src), "\n") {
					for _, m := range cannotRe.FindAllStringSubmatch(line, -1) {
						s, _ := strconv.Unquote(`"` + m[1] + `"`)
						want[key{abs, i + 1}] = append(want[key{abs, i + 1}], s)
					}
				}
				return nil
			})
			if len(want) == 0 {
				t.Fatal("fixture has no CANNOT annotations")
			}
			res, err := Translate([]string{dir}, fixtureOptions(rootHeader(dir)))
			if err != nil {
				t.Fatal(err)
			}
			if res.OK() {
				t.Fatal("translation succeeded; want errors")
			}
			got := map[key][]string{}
			for _, d := range res.Errors {
				abs, _ := filepath.Abs(d.Pos.Filename)
				got[key{abs, d.Pos.Line}] = append(got[key{abs, d.Pos.Line}], d.Msg)
			}
			for k, subs := range want {
				for _, s := range subs {
					found := false
					for _, m := range got[k] {
						found = found || strings.Contains(m, s)
					}
					if !found {
						t.Errorf("%s:%d: no diagnostic containing %q (got %q)", filepath.Base(k.file), k.line, s, got[k])
					}
				}
			}
			for k, ms := range got {
				if want[k] == nil {
					t.Errorf("unexpected diagnostic at %s:%d: %s", k.file, k.line, strings.Join(ms, "; "))
				}
			}
		})
	}
}

// exportedNames adds the exported top-level names (and methods, as
// T.M) of a source file to names[its directory].
func exportedNames(t *testing.T, name string, src []byte, names map[string]map[string]bool) {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	dir := filepath.ToSlash(filepath.Dir(name))
	if names[dir] == nil {
		names[dir] = map[string]bool{}
	}
	add := func(n string) {
		if ast.IsExported(n[strings.LastIndex(n, ".")+1:]) {
			names[dir][n] = true
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil && len(d.Recv.List) == 1 {
				add(baseTypeName(d.Recv.List[0].Type) + "." + d.Name.Name)
			} else {
				add(d.Name.Name)
			}
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.TypeSpec:
					add(sp.Name.Name)
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						add(n.Name)
					}
				}
			}
		}
	}
}

// TestTranslateLibrary: library roots (0031 decision 2). Each
// testdata/translate/lib/NAME/ is a Go module whose root package is a
// library (with local imports). Its translation must equal the golden
// tree NAME.gbc.golden/, be identical when translated again and pass gbc
// check without a main; the hand-written GBC program NAME.gbcmain, placed
// in cmd/demo of the translated module, must build, run leak-free and
// print what its Go twin NAME.gomain prints against the original library.
func TestTranslateLibrary(t *testing.T) {
	dirs := modFixtures(t, "lib")
	if len(dirs) == 0 {
		t.Fatal("no library fixtures")
	}
	for _, dir := range dirs {
		dir := dir
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			res, err := Translate([]string{dir}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK() {
				t.Fatalf("translation failed:\n%s", diagList(res.Errors))
			}
			again, err := Translate([]string{dir}, Options{})
			if err != nil || !sameTree(again.Files, res.Files) {
				t.Errorf("a second translation differs (err %v)", err)
			}
			golden := dir + ".gbc.golden"
			if *update {
				os.RemoveAll(golden)
				writeTree(t, golden, res.Files)
			} else if want := readTree(golden); len(want) == 0 {
				t.Fatalf("missing %s (run with -update)", golden)
			} else if !sameTree(res.Files, want) {
				t.Errorf("translation differs from %s", filepath.Base(golden))
			}
			out := t.TempDir()
			writeTree(t, out, res.Files)
			if _, ok := res.Files["go.mod"]; !ok {
				gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
				writeTree(t, out, map[string][]byte{"go.mod": gomod})
			}
			if r := driver.CheckPaths([]string{out}); !r.OK() {
				t.Fatalf("gbc check on the translated library:\n%s", r.Diags.String())
			}
			if testing.Short() {
				return
			}
			gbcMain, err := os.ReadFile(dir + ".gbcmain")
			if err != nil {
				t.Fatal(err)
			}
			goMain, err := os.ReadFile(dir + ".gomain")
			if err != nil {
				t.Fatal(err)
			}
			writeTree(t, out, map[string][]byte{"cmd/demo/main.go": gbcMain})
			res2 := driver.CompilePaths([]string{filepath.Join(out, "cmd", "demo")})
			if !res2.OK() {
				t.Fatalf("GBC main does not compile against the translated library:\n%s", res2.Diags.String())
			}
			exe := filepath.Join(t.TempDir(), "prog")
			if err := driver.BuildBinary(res2.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: os.Getenv("GBC_SANITIZE") == "1"}); err != nil {
				t.Fatal(err)
			}
			got, code := run(t, exec.Command(exe), nil)
			goDir := t.TempDir()
			writeTree(t, goDir, readTree(dir))
			writeTree(t, goDir, map[string][]byte{"cmd/demo/main.go": goMain})
			want, wcode := runGoModule(t, filepath.Join(goDir, "cmd", "demo"), nil, nil)
			if got != want || code != wcode {
				t.Errorf("output differs (gbc exit %d, go exit %d)\n--- gbc ---\n%s\n--- go ---\n%s", code, wcode, got, want)
			}
		})
	}
}
