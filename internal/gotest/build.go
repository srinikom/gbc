package gotest

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gbc/internal/driver"
	"gbc/internal/gofiles"
)

// The test build (0040 "gbc test"): the module is mirrored with
// symbolic links, except along the path to the package under test.
// There the package's directory links its files and internal test files
// and carries gofiles.TestMarker, so every loader lists the test files
// with the package. The external test package and the runner get their
// own subdirectories. File names, and so the positions tests print, are
// those of the package.
const (
	xtestDir = "zz_gbc_xtest"
	mainDir  = "zz_gbc_testmain"
	// userMain is what a package main's own func main is renamed to in
	// its test build: the runner is the program's main.
	userMain = "gbcTestUserMain"
)

// Layout is a prepared test build.
type Layout struct {
	Root     string // the mirror's root (the module root's mirror)
	ModRoot  string // the module root it mirrors
	Main     string // the runner's directory: what to compile
	Import   string // the package's import path
	Tests    []Func // the tests the runner runs (after -run)
	GBCTests []Func
	Examples []Func // the examples it runs: with an output comment
	// the fuzz targets it runs (after -run), and their corpus files
	Fuzz, GBCFuzz []Func
	corpus        map[string][]corpusFile
	// the benchmarks it runs (those -bench matches)
	Benchmarks, GBCBenchmarks []Func
	cleanup                   bool
}

// Remove deletes a layout made outside the cache.
func (l *Layout) Remove() {
	if l.cleanup {
		os.RemoveAll(l.Root)
	}
}

// Prepare lays out the test build of p in the cache directory selected
// by cache (driver.CacheDir; a temporary directory when off), running
// the tests and examples whose names match run (nil: all) and the
// benchmarks whose names match bench (nil: none).
func Prepare(p *Package, cache string, run, bench *regexp.Regexp) (*Layout, error) {
	dir, err := filepath.Abs(p.Dir)
	if err != nil {
		return nil, err
	}
	modRoot, modPath, err := findModule(dir)
	if err != nil {
		return nil, err
	}
	if modRoot == "" {
		if p.Name != "main" {
			return nil, fmt.Errorf("gbc test: %s: a package other than main needs a go.mod", p.Dir)
		}
		modRoot = dir
	}
	rel, err := filepath.Rel(modRoot, dir)
	if err != nil {
		return nil, err
	}
	l := &Layout{ModRoot: modRoot}
	sum := sha256.Sum256([]byte(dir))
	if cd := driver.CacheDir(cache); cd != "" {
		l.Root = filepath.Join(cd, "test", hex.EncodeToString(sum[:8]))
	} else if l.Root, err = os.MkdirTemp("", "gbc-test-"); err != nil {
		return nil, err
	} else {
		l.cleanup = true
	}
	if err := os.RemoveAll(l.Root); err != nil {
		return nil, err
	}
	l.Import = modPath
	if rel != "." {
		l.Import += "/" + filepath.ToSlash(rel)
	}
	for _, t := range p.Tests {
		if run == nil || run.MatchString(t.Name) {
			l.Tests = append(l.Tests, t)
		}
	}
	for _, t := range p.GBCTests {
		if run == nil || run.MatchString(t.Name) {
			l.GBCTests = append(l.GBCTests, t)
		}
	}
	l.corpus = map[string][]corpusFile{}
	for _, fz := range slices.Concat(p.Fuzz, p.GBCFuzz) {
		if run != nil && !run.MatchString(fz.Name) {
			continue
		}
		if _, ok := l.corpus[fz.Name]; !ok {
			if l.corpus[fz.Name], err = readCorpus(dir, fz.Name); err != nil {
				return nil, err
			}
		}
	}
	for _, fz := range p.Fuzz {
		if run == nil || run.MatchString(fz.Name) {
			l.Fuzz = append(l.Fuzz, fz)
		}
	}
	for _, fz := range p.GBCFuzz {
		if run == nil || run.MatchString(fz.Name) {
			l.GBCFuzz = append(l.GBCFuzz, fz)
		}
	}
	for _, e := range p.Examples {
		if e.Run && (run == nil || run.MatchString(e.Name)) {
			l.Examples = append(l.Examples, e)
		}
	}
	if bench != nil {
		for _, b := range p.Benchmarks {
			if bench.MatchString(b.Name) {
				l.Benchmarks = append(l.Benchmarks, b)
			}
		}
		for _, b := range p.GBCBenchmarks {
			if bench.MatchString(b.Name) {
				l.GBCBenchmarks = append(l.GBCBenchmarks, b)
			}
		}
	}
	// the path down to the package, linking everything beside it
	cur, out := modRoot, l.Root
	parts := []string{}
	if rel != "." {
		parts = strings.Split(filepath.ToSlash(rel), "/")
	}
	for _, part := range parts {
		if err := linkDir(cur, out, part, nil); err != nil {
			return nil, err
		}
		cur, out = filepath.Join(cur, part), filepath.Join(out, part)
	}
	// the package: its files and internal test files, not the external
	// ones; a package main's func main renamed
	skip := map[string]bool{}
	for _, f := range append(append([]string(nil), p.External...), p.GBCExternal...) {
		skip[filepath.Base(f)] = true
	}
	if err := linkDir(cur, out, "", skip); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(out, gofiles.TestMarker), nil, 0o644); err != nil {
		return nil, err
	}
	if p.Name == "main" {
		if err := renameMain(cur, out); err != nil {
			return nil, err
		}
	}
	if len(p.External)+len(p.GBCExternal) > 0 {
		xd := filepath.Join(out, xtestDir)
		if err := os.MkdirAll(xd, 0o755); err != nil {
			return nil, err
		}
		for name := range skip {
			if err := os.Symlink(filepath.Join(cur, name), filepath.Join(xd, name)); err != nil {
				return nil, err
			}
		}
		if err := os.WriteFile(filepath.Join(xd, gofiles.TestMarker), nil, 0o644); err != nil {
			return nil, err
		}
	}
	l.Main = out
	if p.Name != "main" {
		l.Main = filepath.Join(out, mainDir)
		if err := os.MkdirAll(l.Main, 0o755); err != nil {
			return nil, err
		}
	}
	goSrc, gbcSrc := l.runner(p)
	if err := os.WriteFile(filepath.Join(l.Main, "zz_gbc_testmain.go"), goSrc, 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(l.Main, "zz_gbc_testmain_gbc.go"), gbcSrc, 0o644); err != nil {
		return nil, err
	}
	return l, nil
}

// linkDir creates out and links into it every entry of dir except
// keep (made a directory by the caller's next step) and skip.
func linkDir(dir, out, keep string, skip map[string]bool) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		n := e.Name()
		if n == keep || skip[n] || n == xtestDir || n == mainDir || n == gofiles.TestMarker {
			continue
		}
		if err := os.Symlink(filepath.Join(dir, n), filepath.Join(out, n)); err != nil {
			return err
		}
	}
	if keep != "" {
		return os.MkdirAll(filepath.Join(out, keep), 0o755)
	}
	return nil
}

// renameMain replaces the links of the files of package main (in dir,
// mirrored in out) that declare func main with copies in which it is
// named userMain: the runner is the test binary's main. Lines and
// columns before the name are unchanged.
func renameMain(dir, out string) error {
	for _, tag := range []bool{false, true} {
		names, err := gofiles.List(out, tag)
		if err != nil {
			return err
		}
		for _, n := range names {
			if strings.HasSuffix(n, "_test.go") {
				continue
			}
			src, err := os.ReadFile(n)
			if err != nil {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, n, src, parser.SkipObjectResolution)
			if err != nil {
				continue // reported by the compiler
			}
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "main" {
					off := fset.Position(fd.Name.Pos()).Offset
					edited := append(append(append([]byte(nil), src[:off]...), userMain...), src[off+len("main"):]...)
					if err := os.Remove(n); err != nil {
						return err
					}
					if err := os.WriteFile(n, edited, 0o644); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// runner returns the runner's Go file and its GBC twin. The Go twin
// gives the translator the tests' uses (each called directly, so its
// *testing.T is inferred mut, not kept owned as a function value would
// be); the GBC twin, compiled by gbc, runs them through testing.Main or
// the package's TestMain.
func (l *Layout) runner(p *Package) (goSrc, gbcSrc []byte) {
	qual := func(f Func) string {
		switch {
		case p.Name == "main" && !f.External:
			return f.Name
		case f.External:
			return "px." + f.Name
		}
		return "p." + f.Name
	}
	imports := func(fs ...[]Func) []string {
		var in, ex bool
		for _, t := range slices.Concat(append(fs, l.Examples)...) {
			ex = ex || t.External
			in = in || !t.External
		}
		tm := p.TestMain
		in = in || tm != nil && !tm.External
		ex = ex || tm != nil && tm.External
		var out []string
		if in && p.Name != "main" {
			out = append(out, fmt.Sprintf("p %q", l.Import))
		}
		if ex {
			out = append(out, fmt.Sprintf("px %q", l.Import+"/"+xtestDir))
		}
		return out
	}
	var g, b bytes.Buffer
	header := "// Code generated by gbc test (M52 T4). DO NOT EDIT.\n\npackage main\n\n"
	g.WriteString("//go:build !gbc\n\n" + header + "import (\n\t\"testing\"\n")
	for _, im := range imports(l.Tests, l.Benchmarks, l.Fuzz) {
		fmt.Fprintf(&g, "\t%s\n", im)
	}
	g.WriteString(")\n\nfunc main() {\n\ttests := []testing.InternalTest{\n")
	for _, t := range l.Tests {
		fmt.Fprintf(&g, "\t\t{Name: %q, F: func(t *testing.T) { %s(t) }},\n", t.Name, qual(t))
	}
	g.WriteString("\t}\n\tbenchmarks := []testing.InternalBenchmark{\n")
	for _, b := range l.Benchmarks {
		fmt.Fprintf(&g, "\t\t{Name: %q, F: func(b *testing.B) { %s(b) }},\n", b.Name, qual(b))
	}
	g.WriteString("\t}\n\tfuzz := []func(*testing.F){\n")
	for _, fz := range l.Fuzz {
		fmt.Fprintf(&g, "\t\tfunc(f *testing.F) { %s(f) },\n", qual(fz))
	}
	g.WriteString("\t}\n\t_ = fuzz\n\texamples := []testing.InternalExample{\n")
	for _, e := range l.Examples {
		fmt.Fprintf(&g, "\t\t{Name: %q, F: %s, Output: %q, Unordered: %v},\n", e.Name, qual(e), e.Output, e.Unordered)
	}
	g.WriteString("\t}\n")
	g.WriteString("\ttesting.Main(func(string, string) (bool, error) { return true, nil }, tests, benchmarks, examples)\n}\n")
	if tm := p.TestMain; tm != nil {
		// TestMain's use: a call with a parameter, not with a local
		// declared without a value (a nil *testing.M, which the
		// translator rejects since GBC's testing.M is a value).
		fmt.Fprintf(&g, "\nfunc gbcTestMain(m *testing.M) { %s(m) }\n", qual(*tm))
	}

	fuzz, usesMath := l.fuzzTable(qual)
	b.WriteString("//go:build gbc\n\n" + header + "import (\n")
	if usesMath {
		b.WriteString("\tgbctestmath \"math\"\n")
	}
	b.WriteString("\tgbctestos \"os\"\n\t\"testing\"\n")
	for _, im := range imports(l.GBCTests, l.GBCBenchmarks, l.GBCFuzz) {
		fmt.Fprintf(&b, "\t%s\n", im)
	}
	b.WriteString(")\n\nfunc main() {\n\ttests := []testing.InternalTest{\n")
	for _, t := range l.GBCTests {
		fmt.Fprintf(&b, "\t\t{Name: %q, F: &func(t mut[testing.T]) { %s(t) }},\n", t.Name, qual(t))
	}
	b.WriteString("\t}\n\tbenchmarks := []testing.InternalBenchmark{\n")
	for _, bm := range l.GBCBenchmarks {
		fmt.Fprintf(&b, "\t\t{Name: %q, F: &func(b mut[testing.B]) { %s(b) }},\n", bm.Name, qual(bm))
	}
	b.WriteString("\t}\n" + fuzz + "\texamples := []testing.InternalExample{\n")
	for _, e := range l.Examples {
		fmt.Fprintf(&b, "\t\t{Name: %q, F: &func() { %s() }, Output: %q, Unordered: %v},\n", e.Name, qual(e), e.Output, e.Unordered)
	}
	fmt.Fprintf(&b, "\t}\n\tm := testing.MainStart(%q, tests, benchmarks, fuzz, examples)\n", l.Import)
	if tm := p.TestMain; tm != nil {
		fmt.Fprintf(&b, "\t%s(mut(m))\n\tgbctestos.Exit(m.ExitCode())\n}\n", qual(*tm))
	} else {
		b.WriteString("\tgbctestos.Exit(m.Run())\n}\n")
	}
	return g.Bytes(), b.Bytes()
}

// fuzzTable returns the GBC runner's table of fuzz targets, with their
// corpus files' values as literals, and whether a value needs math.
func (l *Layout) fuzzTable(qual func(Func) string) (string, bool) {
	var b strings.Builder
	usesMath := false
	b.WriteString("\tfuzz := []testing.InternalFuzzTarget{\n")
	for _, fz := range l.GBCFuzz {
		fmt.Fprintf(&b, "\t\t{Name: %q, F: &func(f mut[testing.F]) { %s(f) }, Corpus: []testing.CorpusEntry{\n", fz.Name, qual(fz))
		for _, cf := range l.corpus[fz.Name] {
			fmt.Fprintf(&b, "\t\t\t{Path: %q", filepath.ToSlash(cf.Path))
			var vals []string
			msg := cf.Err
			for _, v := range cf.Values {
				e, m, ok := gbcValue(v)
				if !ok {
					// a type fuzzing does not support
					msg = fmt.Sprintf("gbc test: a %T value is not supported", v)
					break
				}
				usesMath = usesMath || m
				vals = append(vals, e)
			}
			if msg != "" {
				fmt.Fprintf(&b, ", Err: %q},\n", msg)
			} else {
				fmt.Fprintf(&b, ", Values: []any{%s}},\n", strings.Join(vals, ", "))
			}
		}
		b.WriteString("\t\t}},\n")
	}
	b.WriteString("\t}\n")
	return b.String(), usesMath
}

// findModule returns the directory and path of the module dir is in
// ("" outside a module).
func findModule(dir string) (root, path string, err error) {
	for d := dir; ; d = filepath.Dir(d) {
		data, err := os.ReadFile(filepath.Join(d, "go.mod"))
		if err == nil {
			sc := bufio.NewScanner(bytes.NewReader(data))
			for sc.Scan() {
				if f := strings.Fields(sc.Text()); len(f) >= 2 && f[0] == "module" {
					return d, strings.Trim(f[1], `"`), nil
				}
			}
			return "", "", fmt.Errorf("%s has no module line", filepath.Join(d, "go.mod"))
		}
		if filepath.Dir(d) == d {
			return "", "", nil
		}
	}
}
