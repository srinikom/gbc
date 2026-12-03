package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestPinnedAPI (M48 T5): testdata/gosrc/pins pins the modes of package
// stack's exported functions and methods with //gbc:param and
// //gbc:recv. The program prints what go run prints, and the lowered
// signatures stay the same when the bodies change in ways that would
// change the inferred modes; without the pin the same edit does change
// the signature.
func TestPinnedAPI(t *testing.T) {
	const fixture = "../../testdata/gosrc/pins"
	res := Compile([]string{fixture}, Options{})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, fixture); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}
	before := signatures(t, res)
	for _, want := range []string{
		"func (st mut[Stack]) Push(s string)",
		"func (st mut[Stack]) Len() int",
		"func (st ref[Stack]) Top() string",
		"func Total(xs mutview[int]) int",
		"func Keys(m ref[map[string]int]) int",
	} {
		if !strings.Contains(before, want) {
			t.Errorf("missing %q in\n%s", want, before)
		}
	}

	// body edits: Top binds a local, Total writes xs (unpinned, Total
	// would go from view to mutview: the control below)
	dir := copyTree(t, fixture)
	file := filepath.Join(dir, "stack", "stack.go")
	edit(t, file, "func (st *Stack) Top() string { return st.items[len(st.items)-1] }",
		"func (st *Stack) Top() string { s := st.items[len(st.items)-1]; return s }")
	edit(t, file, "for _, x := range xs {", "xs[0] = xs[0]\n\tfor _, x := range xs {")
	res2 := Compile([]string{dir}, Options{})
	if !res2.OK() {
		t.Fatalf("after body edits:\n%s", res2.Diags)
	}
	if after := signatures(t, res2); after != before {
		t.Errorf("signatures changed with the bodies:\n%s\nwant\n%s", after, before)
	}

	// control: without the pin, Total's mode follows its body (view)
	dir = copyTree(t, fixture)
	file = filepath.Join(dir, "stack", "stack.go")
	edit(t, file, "//gbc:param xs=mutview\n", "")
	res3 := Compile([]string{dir}, Options{})
	if s := signatures(t, res3); !strings.Contains(s, "func Total(xs view[int]) int") {
		t.Errorf("unpinned Total:\n%s", s)
	}
	edit(t, file, "for _, x := range xs {", "xs[0] = xs[0]\n\tfor _, x := range xs {")
	res4 := Compile([]string{dir}, Options{})
	if s := signatures(t, res4); !strings.Contains(s, "func Total(xs mutview[int]) int") {
		t.Errorf("unpinned Total after the write:\n%s", s)
	}
}

// signatures lists the lowered stack package's func lines, sorted.
func signatures(t *testing.T, res *Result) string {
	t.Helper()
	var sigs []string
	for _, l := range res.Lowered {
		if !strings.HasSuffix(l.Pkg, "/stack") {
			continue
		}
		for _, line := range strings.Split(string(l.Src), "\n") {
			if sig, _, ok := strings.Cut(line, " {"); ok && strings.HasPrefix(line, "func ") {
				sigs = append(sigs, sig)
			}
		}
	}
	if len(sigs) == 0 {
		t.Fatal("no lowered stack package")
	}
	sort.Strings(sigs)
	return strings.Join(sigs, "\n")
}

func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func edit(t *testing.T, file, old, new string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil || !bytes.Contains(b, []byte(old)) {
		t.Fatalf("%s: %q not found (%v)", file, old, err)
	}
	if err := os.WriteFile(file, bytes.Replace(b, []byte(old), []byte(new), 1), 0o644); err != nil {
		t.Fatal(err)
	}
}
