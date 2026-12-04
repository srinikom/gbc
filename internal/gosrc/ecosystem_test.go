package gosrc

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
)

// The ecosystem corpus harness (M50 T11, docs/ecosystem.md): `make
// ecosystem` downloads each module of ecosystem/corpus.txt at its pinned
// version through the go command (network needed; not part of make
// check), copies it out of the read-only module cache, resolves its
// requirements (go mod tidy) and compiles each of its packages (go list
// ./..., non-test files) in Go-source mode as gbc check does. Each
// package's status is compared with ecosystem/manifest.txt:
//
//	ok              compiles
//	needs-hints     every error suggests a directive (in the module's
//	                own files) or a gbc.hints entry (its dependencies')
//	crash           the compiler panicked (a bug)
//	blocked:REASON  an error no directive fixes; REASON comes from the
//	                first such error: reflect, unsafe, cgo,
//	                stdlib:PKG.NAME (a function GBC's package lacks),
//	                pkg:PATH (a package GBC does not provide), resolve,
//	                a common translator rejection (ecoKinds:
//	                borrowing-struct, fmt-interface, nil-reference,
//	                move, not-addressable, waitgroup, global-mutation),
//	                or the diagnostic category (translate, borrow, ...)
//
// A status that differs from the manifest fails the test;
// -update-ecosystem rewrites the manifest instead. GBC_ECOSYSTEM_DIAGS=1
// prints every package's diagnostics (with -v), for the blocker report.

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

// readEcoManifest maps a package path to its recorded status.
func readEcoManifest(t *testing.T, file string) map[string]string {
	b, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		fs := strings.Fields(l)
		if len(fs) != 2 {
			t.Fatalf("%s: malformed line %q", file, l)
		}
		m[fs[0]] = fs[1]
	}
	return m
}

var (
	ecoReflectRe = regexp.MustCompile(`uses package (reflect|unsafe) |uses cgo |package (reflect|unsafe) |cgo is not supported`)
	ecoStdRe     = regexp.MustCompile(`(\w+)\.(\w+) is not provided by GBC's package (\S+)`)
	ecoPkgRe     = regexp.MustCompile(`package ([\w./-]+) (?:is not|depends on|is not provided)|(?:import|cannot find package) "([^"]+)": (?:not a standard|it is neither)`)
	ecoFixRe     = regexp.MustCompile(`add //gbc:|to gbc\.hints under`)
	ecoCatRe     = regexp.MustCompile(`: error\[(\w+)\]: `)
)

// ecoKinds name the translator's common rejections.
var ecoKinds = []struct {
	name string
	re   *regexp.Regexp
}{
	{"borrowing-struct", regexp.MustCompile(` borrows and cannot |literal leaves \w+ unset; a borrowing field`)},
	{"fmt-interface", regexp.MustCompile(`cannot translate: printing `)},
	{"nil-reference", regexp.MustCompile(`GBC references are never nil|mismatched types ref\[.*\] and untyped nil`)},
	{"move", regexp.MustCompile(`is used after it was moved|cannot move out of`)},
	{"not-addressable", regexp.MustCompile(`must be borrowed but is not addressable`)},
	{"waitgroup", regexp.MustCompile(`GBC WaitGroups only run goroutines`)},
	{"global-mutation", regexp.MustCompile(`GBC globals are read-only`)},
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
		{`m@v1/a.go:1:2: error[translate]: lib.Equal uses package reflect (reflect.DeepEqual), which ...`, "blocked:reflect"},
		{"a.go:1:2: error[translate]: cannot translate: strings.Title is not provided by GBC's package strings (docs/design/0014-stdlib.md)", "blocked:stdlib:strings.Title"},
		{"a.go:1:2: error[translate]: cannot translate: package unsafe is not supported: GBC has no unchecked pointer operations in safe code", "blocked:unsafe"},
		{"a.go:1:2: error[translate]: cannot translate: cgo is not supported", "blocked:cgo"},
		{`a.go:1:2: error[borrow]: use of moved value x`, "blocked:borrow"},
		{"a.go:1:2: error[translate]: cannot translate: Node borrows and cannot be passed to or returned from a function", "blocked:borrowing-struct"},
		{"a.go:1:2: error[translate]: cannot translate: Node.Next is compared with nil; GBC references are never nil", "blocked:nil-reference"},
		{"a.go:1:2: error[translate]: cannot translate: buf.WriteString undefined", "blocked:translate"},
		{`a.go:1:2: error[translate]: cannot translate: cannot find package "math/big": it is neither in module m nor a GBC standard-library package`, "blocked:pkg:math/big"},
	} {
		if got := ecoStatus(c.diags); got != c.want {
			t.Errorf("ecoStatus(%q) = %s, want %s", c.diags, got, c.want)
		}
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
	want := readEcoManifest(t, filepath.Join(root, "manifest.txt"))
	work := t.TempDir()
	var mu sync.Mutex
	got := map[string]string{}
	t.Run("modules", func(t *testing.T) {
		for _, m := range mods {
			m := m
			t.Run(strings.ReplaceAll(m.path, "/", "_"), func(t *testing.T) {
				t.Parallel()
				for pkg, st := range ecoModuleStatuses(t, work, m) {
					mu.Lock()
					got[pkg] = st
					mu.Unlock()
				}
			})
		}
	})
	if t.Failed() {
		return
	}
	if *updateEcosystem {
		writeEcoManifest(t, filepath.Join(root, "manifest.txt"), mods, got)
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
	}
}

// ecoModuleStatuses prepares a writable copy of module m and compiles
// each of its packages.
func ecoModuleStatuses(t *testing.T, work string, m ecoModule) map[string]string {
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
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		path, pdir, _ := strings.Cut(l, " ")
		st := ecoCompile(pdir)
		res[path] = st
		t.Logf("%s %s", path, st)
	}
	return res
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
		return "ok"
	}
	if os.Getenv("GBC_ECOSYSTEM_DIAGS") != "" {
		fmt.Fprintf(os.Stderr, "=== %s\n%s", dir, r.Diags.String())
	}
	return ecoStatus(r.Diags.String())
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

func writeEcoManifest(t *testing.T, file string, mods []ecoModule, got map[string]string) {
	var b strings.Builder
	b.WriteString(`# Status of each package of the ecosystem corpus (ecosystem/corpus.txt)
# compiled by gbc in Go-source mode (M50 T11). Checked by TestEcosystem
# (internal/gosrc/ecosystem_test.go) under make ecosystem; rewritten by
# -update-ecosystem. Statuses: ok, needs-hints, blocked:REASON (see the
# test). docs/ecosystem.md summarizes them.
`)
	counts := map[string]int{}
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
			fmt.Fprintf(&b, "%s %s\n", p, got[p])
			counts[strings.SplitN(got[p], ":", 2)[0]]++
		}
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("ok %d, needs-hints %d, blocked %d", counts["ok"], counts["needs-hints"], counts["blocked"])
}
