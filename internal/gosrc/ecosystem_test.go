package gosrc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

// The ecosystem corpus harness (M50 T11, docs/ecosystem.md): `make
// ecosystem` downloads each module of ecosystem/corpus.txt at its pinned
// version through the go command (network needed; not part of make
// check), copies it out of the read-only module cache, resolves its
// requirements (go mod tidy) and compiles each of its packages (go list
// ./..., non-test files) in Go-source mode as gbc check does. Each
// package's status is compared with ecosystem/manifest.txt:
//
//	ok              compiles; a main package also runs (no arguments,
//	                empty input) with the stdout and exit status of
//	                the go-built program (T14)
//	wrong           a main package compiles but its output or exit
//	                status differs from Go's
//	needs-hints     every error suggests a directive (in the module's
//	                own files) or a gbc.hints entry (its dependencies')
//	crash           the compiler panicked (a bug)
//	blocked:REASON  an error no directive fixes; REASON comes from the
//	                first such error: reflect, unsafe, cgo,
//	                stdlib:PKG.NAME (a function GBC's package lacks),
//	                pkg:PATH (a package GBC does not provide), resolve,
//	                a common translator rejection (ecoKinds:
//	                borrowing-struct, fmt-interface, nil-reference,
//	                move, not-addressable, waitgroup, global-mutation,
//	                owns-and-borrows, string-bytes, named-func-type,
//	                struct-equality, reflect-setter,
//	                missing-package-cascade, append-copy, mutex-region,
//	                errors-as, nil-value),
//	                or the diagnostic category (translate, borrow, ...)
//
// Each package's tests are compared too (M52 T11, the manifest's second
// column): go test -json -short -vet=off and gbc test -v -short run over the
// module copy (gotest.Parity, through EcoTestParity) and every test's
// outcome (PASS, FAIL, SKIP) is compared:
//
//	tests:same            every test and the package have the same outcome
//	tests:differ          some outcome differs
//	tests:none            no test files
//	tests:needs-hints     gbc test cannot build the tests, and every
//	                      error suggests a directive or hint
//	tests:blocked:REASON  gbc test cannot build the tests; REASON as
//	                      above (ecoStatus), build (the C build failed)
//	                      or setup (the test files were rejected)
//	tests:go-build-failed go test cannot build them (vet off): nothing to compare
//	tests:crash           the compiler panicked (a bug)
//
// A status that differs from the manifest, in either column, fails the
// test; -update-ecosystem rewrites the manifest instead. GBC_ECOSYSTEM_DIAGS=1
// prints every package's diagnostics (with -v); GBC_ECOSYSTEM_REPORT=FILE
// writes the blocker report over every error (T12, docs/ecosystem.md);
// GBC_ECOSYSTEM_DIRECTIVES=1 also inserts the suggested directives and
// logs their count per KLOC (T13).

var updateEcosystem = flag.Bool("update-ecosystem", false, "rewrite ecosystem/manifest.txt from this run")

type ecoModule struct{ path, version string }

func readCorpus(t *testing.T, file string) []ecoModule {
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var mods []ecoModule
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		fs := strings.Fields(l)
		if len(fs) != 2 {
			t.Fatalf("%s: malformed line %q", file, l)
		}
		mods = append(mods, ecoModule{fs[0], fs[1]})
	}
	return mods
}

// readEcoManifest maps a package path to its recorded status and, from
// the optional second column, its tests' status (absent: none recorded).
func readEcoManifest(t *testing.T, file string) (status, tests map[string]string) {
	b, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	status, tests = map[string]string{}, map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		fs := strings.Fields(l)
		if len(fs) != 2 && (len(fs) != 3 || !strings.HasPrefix(fs[2], "tests:")) {
			t.Fatalf("%s: malformed line %q", file, l)
		}
		status[fs[0]] = fs[1]
		if len(fs) == 3 {
			tests[fs[0]] = fs[2]
		}
	}
	return status, tests
}

// EcoTests is one package's go test parity (gotest.PackageParity).
type EcoTests struct {
	Kind  string // gotest.Parity* ("same", "differ", "build-failed", ...)
	Diags string // gbc test's messages when it could not build the tests
	Diffs []string
}

// EcoTestParity runs go test and gbc test over the module in dir and
// returns each package's parity by import path. It is set by
// ecosystem_parity_test.go: package gotest imports this package, so
// only the external test package can call it.
var EcoTestParity func(dir string) (map[string]EcoTests, error)

// ecoTestsStatus is the manifest's second column for a package's
// parity.
func ecoTestsStatus(r EcoTests) string {
	switch r.Kind {
	case "build-failed":
		var errs []string
		for _, l := range strings.Split(r.Diags, "\n") {
			if strings.Contains(l, ": error[") {
				errs = append(errs, l)
			}
		}
		if len(errs) == 0 {
			return "tests:blocked:build" // the C build failed
		}
		return "tests:" + ecoStatus(strings.Join(errs, "\n"))
	case "setup-failed":
		return "tests:blocked:setup"
	}
	return "tests:" + r.Kind
}

var (
	ecoReflectRe = regexp.MustCompile(`uses package (reflect|unsafe) |uses cgo |package (reflect|unsafe) |cgo is not supported`)
	ecoStdRe     = regexp.MustCompile(`(\w+)\.(\w+) is not provided by GBC's package (\S+)`)
	ecoPkgRe     = regexp.MustCompile(`package ([\w./-]+) (?:is not|depends on|is not provided)|(?:import|cannot find package) "([^"]+)": (?:not a standard|it is neither)`)
	ecoDesignRe  = regexp.MustCompile(`package "([^"]+)" is not provided by GBC by design|(\w+\.\w+) is not provided by GBC by design`) // 0064
	ecoFixRe     = regexp.MustCompile(`add //gbc:|mark [\w.]+(?: \w+)? //gbc:|to gbc\.hints under`)
	ecoCatRe     = regexp.MustCompile(`: error\[(\w+)\]: `)
)

// ecoKinds name the translator's common rejections.
var ecoKinds = []struct {
	name string
	re   *regexp.Regexp
}{
	// a reflect setter shape GBC's MutValue does not express (0057 decision 9)
	{"reflect-setter", regexp.MustCompile(`cannot translate: (reflect\.(Value\.Set|Value\.SetMapIndex|\w+'s result|\w+ outside reflect\.Value\.Set|Append of a Value|ValueOf of a non-pointer)|settable and read-only reflect|a reflect\.Value made by this call|\w+ returns a reflect\.Value that is set|\w+ returns a reference to local \w+: the settable reflect\.Value|\w+ returns a settable reflect\.Value|\w+ and \w+ may be the same reflect\.Value|\w+ is used after (it was stored into|the value reflect\.\w+ built was stored))`)},
	// a Go defined function type (0063 decision 7)
	{"named-func-type", regexp.MustCompile(`cannot be stored in a type definition|cannot use &func literal \(type \*func\(.*\) as type [\w.]+ in|mismatched types [\w.]+ and untyped nil|methods on a named function type`)},
	// == on a struct or array (0063 decision 6)
	{"struct-equality", regexp.MustCompile(`operator [!=]= not defined on .*; GBC has no pointer identity|is not comparable: `)},
	{"borrowing-struct", regexp.MustCompile(` borrows and cannot |literal leaves \w+ unset; a borrowing field|has no zero value \(var \w+\): set|has a zero value here \(var|is declared from another type|holds a \w+ by value in GBC|returns a \w+ by value in GBC`)},
	{"fmt-interface", regexp.MustCompile(`cannot translate: printing `)},
	{"nil-reference", regexp.MustCompile(`GBC references are never nil|mismatched types ref\[.*\] and untyped nil`)},
	{"move", regexp.MustCompile(`is used after it was moved|cannot move out of`)},
	{"not-addressable", regexp.MustCompile(`must be borrowed but is not addressable`)},
	{"waitgroup", regexp.MustCompile(`GBC WaitGroups only run goroutines`)},
	{"global-mutation", regexp.MustCompile(`GBC globals are read-only`)},
	{"owns-and-borrows", regexp.MustCompile(`both owns and borrows its`)},
	{"string-bytes", regexp.MustCompile(`cannot convert .* to type (string|\[\]\w+)$|cannot convert .* to type (string|\[\]\w+)[;(]`)},
	{"missing-package-cascade", regexp.MustCompile(`undefined \(type ref\[invalid type\]|undefined: (rand|bytes|bits|big)\b`)},
	{"append-copy", regexp.MustCompile(`copies the elements, but .* is not|cannot append to a view`)},
	{"mutex-region", regexp.MustCompile(`without a matching Unlock|Unlock without a Lock`)},
	{"errors-as", regexp.MustCompile(`errors\.As\(err, &target\) is translated only`)},
	{"nil-value", regexp.MustCompile(`untyped nil`)},
}

// ecoStatus classifies a package's diagnostics (one per line).
func ecoStatus(diags string) string {
	lines := strings.Split(strings.TrimSpace(diags), "\n")
	for _, l := range lines {
		if ecoFixRe.MatchString(l) {
			continue
		}
		switch m := ecoReflectRe.FindStringSubmatch(l); {
		case m != nil && (m[1] != "" || m[2] != ""):
			return "blocked:" + m[1] + m[2]
		case m != nil:
			return "blocked:cgo"
		}
		if m := ecoDesignRe.FindStringSubmatch(l); m != nil {
			return "blocked:by-design:" + m[1] + m[2]
		}
		if m := ecoStdRe.FindStringSubmatch(l); m != nil {
			return "blocked:stdlib:" + m[3] + "." + m[2]
		}
		if m := ecoPkgRe.FindStringSubmatch(l); m != nil {
			return "blocked:pkg:" + m[1] + m[2]
		}
		if strings.Contains(l, "cannot resolve the module") {
			return "blocked:resolve"
		}
		for _, k := range ecoKinds {
			if k.re.MatchString(l) {
				return "blocked:" + k.name
			}
		}
		if m := ecoCatRe.FindStringSubmatch(l); m != nil {
			return "blocked:" + m[1]
		}
		return "blocked:other"
	}
	return "needs-hints"
}

func TestEcoStatus(t *testing.T) {
	for _, c := range []struct{ diags, want string }{
		{"a.go:1:2: error[translate]: cannot translate: s is used after it was moved (at line 1); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 1 to copy here)", "needs-hints"},
		{"semaphore.go:88:3: error[translate]: cannot translate: s.mu is locked here and s.notifyWaiters would lock it again where it uses s.waiters (GBC locks each access outside a lock region; Go does not lock there): mark notifyWaiters //gbc:locked mu", "needs-hints"},
		{"a.go:1:2: error[translate]: cannot translate: n is shared: mark the variable //gbc:shared", "needs-hints"},
		// M97 T2: the field directive, in the package's files and as a hint
		{"read.go:111:2: error[translate]: cannot translate: Line borrows and cannot be used as a type here (add //gbc:clone above field Line.Token (line 274) to own copies of the slices stored into it, which changes behavior if either is modified afterwards)", "needs-hints"},
		{`golang.org/x/mod@v0.43.0/modfile/print.go:150:2: error[translate]: cannot translate: Line borrows and cannot be stored in an interface (add "field Line.Token //gbc:clone" to gbc.hints under golang.org/x/mod@v0.43.0 (gbc translate -hints) to own copies of the slices stored into it, which changes behavior if either is modified afterwards)`, "needs-hints"},
		{`m@v1/a.go:1:2: error[translate]: lib.Equal uses package reflect (reflect.DeepEqual), which ...`, "blocked:reflect"},
		{"a.go:1:2: error[translate]: cannot translate: reflect.New's result is navigated and set: in GBC it is an owned any", "blocked:reflect-setter"},
		{"a.go:1:2: error[translate]: cannot translate: indirect returns a reflect.Value that is set: GBC's settable reflect.MutValue borrows its target", "blocked:reflect-setter"},
		{"a.go:1:2: error[translate]: cannot translate: pick returns a settable reflect.Value derived from more than one parameter (a or b)", "blocked:reflect-setter"},
		{"a.go:1:2: error[translate]: cannot translate: mk returns a reference to local x: the settable reflect.Value it returns borrows x", "blocked:reflect-setter"},
		{"a.go:1:2: error[translate]: cannot translate: val and valMap may be the same reflect.Value: GBC cannot pass two settable Values of one place to a function", "blocked:reflect-setter"},
		{"a.go:1:2: error[translate]: cannot translate: mval is used after the value reflect.MakeMap built was stored by Set (line 1252): GBC moves", "blocked:reflect-setter"},
		{"a.go:1:2: error[translate]: cannot translate: strings.Title is not provided by GBC's package strings (docs/design/0014-stdlib.md)", "blocked:stdlib:strings.Title"},
		{"a.go:1:2: error[translate]: cannot translate: package unsafe is not supported: GBC has no unchecked pointer operations in safe code", "blocked:unsafe"},
		{"a.go:1:2: error[translate]: cannot translate: cgo is not supported", "blocked:cgo"},
		{`a.go:1:2: error[borrow]: use of moved value x`, "blocked:borrow"},
		{"a.go:1:2: error[translate]: cannot translate: Node borrows and cannot be passed to or returned from a function", "blocked:borrowing-struct"},
		{"a.go:1:2: error[translate]: cannot translate: Node.Next is compared with nil; GBC references are never nil", "blocked:nil-reference"},
		{"a.go:1:2: error[translate]: cannot translate: reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in a type definition; references may only be ...", "blocked:named-func-type"},
		{"a.go:1:2: error[translate]: cannot translate: invalid operation: mismatched types httprouter.Handle and untyped nil", "blocked:named-func-type"},
		{"a.go:1:2: error[translate]: cannot translate: invalid operation: operator == not defined on h (type tlog.Hash); GBC has no pointer identity comparison (compare a key field instead)", "blocked:struct-equality"},
		{"a.go:1:2: error[translate]: cannot translate: invalid operation: a == b (struct T is not comparable: field p has type *U)", "blocked:struct-equality"},
		{"a.go:1:2: error[translate]: cannot translate: buf.WriteString undefined", "blocked:translate"},
		{`a.go:1:2: error[translate]: cannot translate: cannot find package "math/big": it is neither in module m nor a GBC standard-library package`, "blocked:pkg:math/big"},
		{`a.go:1:2: error[translate]: cannot translate: package "unique" is not provided by GBC by design: unique.Make interns values ...`, "blocked:by-design:unique"},
		{`a.go:1:2: error[translate]: cannot translate: runtime.KeepAlive is not provided by GBC by design: a value lives ...`, "blocked:by-design:runtime.KeepAlive"},
	} {
		if got := ecoStatus(c.diags); got != c.want {
			t.Errorf("ecoStatus(%q) = %s, want %s", c.diags, got, c.want)
		}
	}
}

// TestEcoTestsStatus checks the manifest's tests column for each
// parity kind (M52 T11).
func TestEcoTestsStatus(t *testing.T) {
	for _, c := range []struct {
		r    EcoTests
		want string
	}{
		{EcoTests{Kind: "same"}, "tests:same"},
		{EcoTests{Kind: "differ", Diffs: []string{"TestA: go test PASS, gbc test FAIL"}}, "tests:differ"},
		{EcoTests{Kind: "none"}, "tests:none"},
		{EcoTests{Kind: "crash"}, "tests:crash"},
		{EcoTests{Kind: "setup-failed", Diags: "a_test.go:3:6: wrong signature for TestA"}, "tests:blocked:setup"},
		{EcoTests{Kind: "build-failed", Diags: "# m\nm/a_test.go:1:2: error[translate]: lib.Equal uses package reflect (reflect.DeepEqual), which ...\n"}, "tests:blocked:reflect"},
		{EcoTests{Kind: "build-failed", Diags: "# m\nm/a_test.go:1:2: error[translate]: cannot translate: s is used after it was moved (at line 1) (add //gbc:clone above line 1 to copy here)\n"}, "tests:needs-hints"},
		{EcoTests{Kind: "build-failed", Diags: "# m\ncc: error: undefined reference\n"}, "tests:blocked:build"},
	} {
		if got := ecoTestsStatus(c.r); got != c.want {
			t.Errorf("ecoTestsStatus(%+v) = %s, want %s", c.r, got, c.want)
		}
	}
}

// TestEcoManifest: the manifest's lines have one status or a status and
// a tests status (a manifest from before M52 T11 still reads), and
// writeEcoManifest writes what readEcoManifest reads.
func TestEcoManifest(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.txt")
	os.WriteFile(old, []byte("# header\n\n# m v1\nm blocked:reflect\nm/a ok tests:same\n"), 0o644)
	st, tests := readEcoManifest(t, old)
	if st["m"] != "blocked:reflect" || st["m/a"] != "ok" || tests["m"] != "" || tests["m/a"] != "tests:same" || len(tests) != 1 {
		t.Errorf("read %v %v", st, tests)
	}
	file := filepath.Join(dir, "manifest.txt")
	got := map[string]string{"m": "blocked:reflect", "m/a": "ok", "n": "needs-hints"}
	gotTests := map[string]string{"m": "tests:blocked:reflect", "m/a": "tests:differ", "n": "tests:none"}
	writeEcoManifest(t, file, []ecoModule{{"m", "v1"}, {"n", "v2"}}, got, gotTests)
	b, _ := os.ReadFile(file)
	want := ecoManifestHeader + "\n# m v1\nm blocked:reflect tests:blocked:reflect\nm/a ok tests:differ\n\n# n v2\nn needs-hints tests:none\n"
	if string(b) != want {
		t.Errorf("wrote\n%s\nwant\n%s", b, want)
	}
	st, tests = readEcoManifest(t, file)
	if !reflect.DeepEqual(st, got) || !reflect.DeepEqual(tests, gotTests) {
		t.Errorf("read back %v %v", st, tests)
	}
}

// TestEcoDiff checks the differential run: a program that prints what
// go run prints (testdata/gosrc/prune/app), a library (not run), and a
// program whose output differs (a //gbc:clone divergence).
func TestEcoDiff(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if got := ecoCompile("../../testdata/gosrc/prune/app"); got != "ok" {
		t.Errorf("prune/app: %s, want ok", got)
	}
	if got := ecoCompile("../../testdata/gosrc/deps/greet"); got != "ok" {
		t.Errorf("deps/greet (a library): %s, want ok", got)
	}
	// a //gbc:clone divergence: Go prints 9, GBC 1
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/diverge\n\ngo 1.26\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nimport \"fmt\"\n\nfunc main() {\n\ta := []int{1, 2}\n\t//gbc:clone\n\tb := a\n\tb[0] = 9\n\tfmt.Println(a[0], b[0])\n}\n"), 0o644)
	if got := ecoCompile(dir); got != "wrong" {
		t.Errorf("diverging program: %s, want wrong", got)
	}
}

func TestEcosystem(t *testing.T) {
	if os.Getenv("GBC_ECOSYSTEM") == "" {
		t.Skip("set GBC_ECOSYSTEM=1 (make ecosystem): downloads the corpus")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "ecosystem"))
	if err != nil {
		t.Fatal(err)
	}
	mods := readCorpus(t, filepath.Join(root, "corpus.txt"))
	want, wantTests := readEcoManifest(t, filepath.Join(root, "manifest.txt"))
	work := t.TempDir()
	t.Cleanup(func() {
		// before TempDir's removal: a module's tests may leave a
		// directory without permissions (doublestar's nopermission)
		filepath.WalkDir(work, func(p string, d os.DirEntry, err error) error {
			if d != nil && d.IsDir() {
				os.Chmod(p, 0o755)
			}
			return nil
		})
	})
	var mu sync.Mutex
	got, gotTests := map[string]string{}, map[string]string{}
	t.Run("modules", func(t *testing.T) {
		for _, m := range mods {
			m := m
			t.Run(strings.ReplaceAll(m.path, "/", "_"), func(t *testing.T) {
				t.Parallel()
				sts, tests := ecoModuleStatuses(t, work, m)
				mu.Lock()
				for pkg, st := range sts {
					got[pkg] = st
					gotTests[pkg] = tests[pkg]
				}
				mu.Unlock()
			})
		}
	})
	if t.Failed() {
		return
	}
	if f := os.Getenv("GBC_ECOSYSTEM_REPORT"); f != "" {
		writeEcoReport(t, f)
	}
	if *updateEcosystem {
		writeEcoManifest(t, filepath.Join(root, "manifest.txt"), mods, got, gotTests)
		return
	}
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	for k := range want {
		if _, ok := got[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if got[k] != want[k] {
			t.Errorf("%s: status %q, manifest %q (go test ./internal/gosrc -run TestEcosystem -update-ecosystem rewrites it)", k, got[k], want[k])
		}
		if gotTests[k] != wantTests[k] {
			t.Errorf("%s: tests %q, manifest %q (go test ./internal/gosrc -run TestEcosystem -update-ecosystem rewrites it)", k, gotTests[k], wantTests[k])
		}
	}
}

// ecoModuleStatuses prepares a writable copy of module m, compiles
// each of its packages and compares its tests under go test and gbc
// test (the manifest's two columns).
func ecoModuleStatuses(t *testing.T, work string, m ecoModule) (status, tests map[string]string) {
	env := append(os.Environ(), "GOFLAGS=-mod=mod")
	dl := exec.Command("go", "mod", "download", "-json", m.path+"@"+m.version)
	dl.Env = env
	out, err := dl.Output()
	if err != nil {
		t.Fatalf("go mod download %s@%s: %v\n%s", m.path, m.version, err, out)
	}
	var info struct{ Dir string }
	if err := json.Unmarshal(out, &info); err != nil || info.Dir == "" {
		t.Fatalf("go mod download %s: %v\n%s", m.path, err, out)
	}
	dir := filepath.Join(work, strings.ReplaceAll(m.path, "/", "_"))
	if err := ecoCopy(info.Dir, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		// a module from before go.mod (github.com/pkg/errors v0.9.1)
		init := exec.Command("go", "mod", "init", m.path)
		init.Dir, init.Env = dir, env
		if out, err := init.CombinedOutput(); err != nil {
			t.Fatalf("go mod init in %s: %v\n%s", m.path, err, out)
		}
	}
	tidy := exec.Command("go", "mod", "tidy")
	tidy.Dir, tidy.Env = dir, env
	if out, err := tidy.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy in %s: %v\n%s", m.path, err, out)
	}
	ls := exec.Command("go", "list", "-f", "{{.ImportPath}} {{.Dir}}", "./...")
	ls.Dir = dir
	out, err = ls.Output()
	if err != nil {
		t.Fatalf("go list in %s: %v", m.path, err)
	}
	res := map[string]string{}
	pkgs := strings.Split(strings.TrimSpace(string(out)), "\n")
	for _, l := range pkgs {
		path, pdir, _ := strings.Cut(l, " ")
		res[path] = ecoCompile(pdir)
	}
	if EcoTestParity == nil {
		t.Fatal("EcoTestParity is not set (ecosystem_parity_test.go)")
	}
	parity, err := EcoTestParity(dir)
	if err != nil {
		t.Fatalf("%s: %v", m.path, err)
	}
	tests = map[string]string{}
	for _, l := range pkgs {
		path, _, _ := strings.Cut(l, " ")
		r, ok := parity[path]
		if !ok {
			r.Kind = "missing" // gbc test did not find the package
		}
		tests[path] = ecoTestsStatus(r)
		t.Logf("%s %s %s", path, res[path], tests[path])
		for _, d := range r.Diffs {
			t.Logf("  %s", d)
		}
		if os.Getenv("GBC_ECOSYSTEM_DIAGS") != "" && r.Diags != "" {
			fmt.Fprintf(os.Stderr, "=== tests of %s\n%s", path, r.Diags)
		}
	}
	if os.Getenv("GBC_ECOSYSTEM_DIRECTIVES") != "" {
		ecoDirectives(t, m, dir, pkgs)
	}
	return res, tests
}

// ecoDirectives (T13) inserts the directives gbc translate -w would
// insert into every package of the module copy, and logs how many
// there are per thousand lines of non-test Go and each package's status
// after them. The manifest keeps the statuses without directives.
func ecoDirectives(t *testing.T, m ecoModule, dir string, pkgs []string) {
	added, lines := 0, 0
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") && !strings.Contains(p, "/testdata/") {
			if b, err := os.ReadFile(p); err == nil {
				lines += strings.Count(string(b), "\n")
			}
		}
		return nil
	})
	count := func(b []byte) int {
		n := 0
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "//gbc:") {
				n++
			}
		}
		return n
	}
	var after []string
	for _, l := range pkgs {
		path, pdir, _ := strings.Cut(l, " ")
		edited, err := ecoWrite(pdir)
		if err != nil {
			after = append(after, path+" write-error")
			continue
		}
		for f, b := range edited {
			old, _ := os.ReadFile(f)
			added += count(b) - count(old)
			if err := os.WriteFile(f, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		after = append(after, path+" "+ecoCompile(pdir))
	}
	t.Logf("directives %s %s: %d in %d lines (%.1f per KLOC); after: %s", m.path, m.version, added, lines, float64(added)*1000/float64(max(lines, 1)), strings.Join(after, ", "))
}

// ecoWrite runs the -w loop on a package, recovering a compiler panic.
func ecoWrite(dir string) (edited map[string][]byte, err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("panic: %v", e)
		}
	}()
	edited, _, err = translate.WriteDirectives([]string{dir}, translate.Options{})
	return edited, err
}

// ecoCompile compiles one package and classifies the result; a compiler
// panic is the status crash (a bug to fix, not a blocker to count).
func ecoCompile(dir string) (st string) {
	defer func() {
		if e := recover(); e != nil {
			st = "crash"
		}
	}()
	r := Compile([]string{dir}, Options{Lang: "go", Check: true, Cache: "off"})
	if r.OK() {
		return ecoDiff(dir)
	}
	if os.Getenv("GBC_ECOSYSTEM_DIAGS") != "" {
		fmt.Fprintf(os.Stderr, "=== %s\n%s", dir, r.Diags.String())
	}
	ecoDiagsMu.Lock()
	ecoDiags[dir] = r.Diags.String()
	ecoDiagsMu.Unlock()
	return ecoStatus(r.Diags.String())
}

var (
	ecoDiagsMu sync.Mutex
	ecoDiags   = map[string]string{} // package directory -> diagnostics
)

// ecoBlocker names the blocker of one diagnostic line for the report:
// GROUP and KEY, or "" for a line that is not an error.
func ecoBlocker(l string) (group, key string) {
	if !strings.Contains(l, ": error[") {
		return "", ""
	}
	if ecoFixRe.MatchString(l) {
		return "directive", "fixable by a directive or hint"
	}
	if m := ecoReflectRe.FindStringSubmatch(l); m != nil {
		if m[1]+m[2] == "" {
			return "feature", "cgo"
		}
		return "feature", m[1] + m[2]
	}
	if m := ecoStdRe.FindStringSubmatch(l); m != nil {
		return "function", m[3] + "." + m[2]
	}
	if m := ecoPkgRe.FindStringSubmatch(l); m != nil {
		return "package", m[1] + m[2]
	}
	for _, k := range ecoKinds {
		if k.re.MatchString(l) {
			return "translator", k.name
		}
	}
	msg := l
	if i := strings.Index(msg, "cannot translate: "); i >= 0 {
		msg = msg[i+len("cannot translate: "):]
	} else if i := strings.Index(msg, "]: "); i >= 0 {
		msg = msg[i+3:]
	}
	// identifiers and numbers vary; keep the shape of the message
	msg = regexp.MustCompile(`\b[\w.]*\d[\w.]*\b`).ReplaceAllString(msg, "N")
	if len(msg) > 70 {
		msg = msg[:70] + "..."
	}
	return "translator", "other: " + msg
}

// writeEcoReport writes the blocker report (T12): per group, each
// blocker with the number of errors and of packages it appears in.
func writeEcoReport(t *testing.T, file string) {
	type count struct{ errs, pkgs int }
	groups := map[string]map[string]*count{}
	for _, diags := range ecoDiags {
		seen := map[string]bool{}
		for _, l := range strings.Split(diags, "\n") {
			g, k := ecoBlocker(l)
			if g == "" {
				continue
			}
			if groups[g] == nil {
				groups[g] = map[string]*count{}
			}
			c := groups[g][k]
			if c == nil {
				c = &count{}
				groups[g][k] = c
			}
			c.errs++
			if !seen[g+k] {
				seen[g+k] = true
				c.pkgs++
			}
		}
	}
	var b strings.Builder
	for _, g := range []struct{ key, title string }{
		{"package", "Standard-library packages GBC does not provide"},
		{"function", "Standard-library functions GBC's packages lack"},
		{"feature", "Unsupported features (reachable)"},
		{"translator", "Translator rejections"},
		{"directive", "Errors a directive or hint fixes"},
	} {
		var keys []string
		for k := range groups[g.key] {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := groups[g.key][keys[i]], groups[g.key][keys[j]]
			if a.pkgs != b.pkgs {
				return a.pkgs > b.pkgs
			}
			if a.errs != b.errs {
				return a.errs > b.errs
			}
			return keys[i] < keys[j]
		})
		fmt.Fprintf(&b, "### %s\n\n| Blocker | Packages | Errors |\n|---|---|---|\n", g.title)
		if len(keys) == 0 {
			b.WriteString("| (none) | | |\n")
		}
		others, otherErrs := 0, 0
		for _, k := range keys {
			c := groups[g.key][k]
			if strings.HasPrefix(k, "other: ") && c.pkgs < 2 {
				others++
				otherErrs += c.errs
				continue
			}
			fmt.Fprintf(&b, "| %s | %d | %d |\n", strings.ReplaceAll(k, "|", "\\|"), c.pkgs, c.errs)
		}
		if others > 0 {
			fmt.Fprintf(&b, "| %d other messages, each in one package | | %d |\n", others, otherErrs)
		}
		b.WriteString("\n")
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ecoDiff (T14) runs a main package that compiles, built by gbc and by
// go, with no arguments and empty input, and compares stdout and the
// exit status: "ok" when equal (or not a program), "wrong" otherwise.
func ecoDiff(dir string) string {
	ls := exec.Command("go", "list", "-f", "{{.Name}}", ".")
	ls.Dir = dir
	if out, err := ls.Output(); err != nil || strings.TrimSpace(string(out)) != "main" {
		return "ok"
	}
	r := Compile([]string{dir}, Options{Lang: "go", Cache: "off"})
	if !r.OK() {
		return ecoStatus(r.Diags.String())
	}
	work, err := os.MkdirTemp("", "gbc-eco-")
	if err != nil {
		return "wrong"
	}
	defer os.RemoveAll(work)
	gbcExe, goExe := filepath.Join(work, "gbc.out"), filepath.Join(work, "go.out")
	if err := driver.BuildBinary(r.Out, gbcExe, driver.BuildOptions{Opt: "-O1"}); err != nil {
		return "blocked:build"
	}
	build := exec.Command("go", "build", "-o", goExe, ".")
	build.Dir = dir
	if err := build.Run(); err != nil {
		return "ok" // go itself cannot build it: nothing to compare
	}
	run := func(exe string) (string, int) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe)
		cmd.Dir = work
		var out bytes.Buffer
		cmd.Stdout = &out
		err := cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			code = -1
		}
		return out.String(), code
	}
	gout, gcode := run(gbcExe)
	wout, wcode := run(goExe)
	if gout != wout || gcode != wcode {
		return "wrong"
	}
	return "ok"
}

// ecoCopy copies a module out of the read-only module cache.
func ecoCopy(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

func writeEcoManifest(t *testing.T, file string, mods []ecoModule, got, gotTests map[string]string) {
	var b strings.Builder
	b.WriteString(ecoManifestHeader)
	counts, testCounts := map[string]int{}, map[string]int{}
	for _, m := range mods {
		fmt.Fprintf(&b, "\n# %s %s\n", m.path, m.version)
		var pkgs []string
		for p := range got {
			if p == m.path || strings.HasPrefix(p, m.path+"/") {
				pkgs = append(pkgs, p)
			}
		}
		sort.Strings(pkgs)
		for _, p := range pkgs {
			if gotTests[p] != "" {
				fmt.Fprintf(&b, "%s %s %s\n", p, got[p], gotTests[p])
			} else {
				fmt.Fprintf(&b, "%s %s\n", p, got[p])
			}
			counts[strings.SplitN(got[p], ":", 2)[0]]++
			testCounts[strings.SplitN(strings.TrimPrefix(gotTests[p], "tests:"), ":", 2)[0]]++
		}
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("ok %d, needs-hints %d, blocked %d", counts["ok"], counts["needs-hints"], counts["blocked"])
	t.Logf("tests: same %d, differ %d, none %d, needs-hints %d, blocked %d, crash %d", testCounts["same"], testCounts["differ"], testCounts["none"], testCounts["needs-hints"], testCounts["blocked"], testCounts["crash"])
}

// ecoManifestHeader heads ecosystem/manifest.txt.
const ecoManifestHeader = `# Status of each package of the ecosystem corpus (ecosystem/corpus.txt)
# compiled by gbc in Go-source mode (M50 T11), then the status of its
# tests under gbc test against go test (M52 T11). Checked by
# TestEcosystem (internal/gosrc/ecosystem_test.go) under make ecosystem;
# rewritten by -update-ecosystem. Statuses: ok, wrong, needs-hints,
# crash, blocked:REASON. Tests: tests:same (every test has go test's
# outcome), tests:differ, tests:none (no test files), tests:needs-hints,
# tests:blocked:REASON (gbc test cannot build them),
# tests:go-build-failed (go test cannot either), tests:crash (see the
# test). docs/ecosystem.md summarizes them.
`
