package gosrc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

// TestLoweringCache (M47 T12): a second compilation of unchanged Go
// input reuses the lowered files; any change to an input file, to the
// package's file list, to the gbc twin or to the translator flags is a
// miss; a warm build's binary is identical to the cold one's.
func TestLoweringCache(t *testing.T) {
	cache := t.TempDir()
	src := filepath.Join(t.TempDir(), "mixed")
	if err := os.CopyFS(src, os.DirFS("../../testdata/gosrc/mixed")); err != nil {
		t.Fatal(err)
	}
	compile := func(t *testing.T, opts translate.Options) (*Result, string) {
		t.Helper()
		var tr strings.Builder
		res := Compile([]string{src}, Options{Cache: cache, Trace: &tr, Translate: opts})
		if !res.OK() || res.Lang != translate.LangGo {
			t.Fatalf("lang %v, errors:\n%s", res.Lang, res.Diags.String())
		}
		switch s := tr.String(); {
		case strings.HasPrefix(s, "lowering cache hit "):
			return res, "hit"
		case strings.HasPrefix(s, "lowering cache miss "):
			return res, "miss"
		default:
			t.Fatalf("trace %q", s)
		}
		return nil, ""
	}
	binary := func(t *testing.T, res *Result) []byte {
		t.Helper()
		exe := filepath.Join(t.TempDir(), "prog")
		if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{Debug: true, Cache: cache}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(exe)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	write := func(t *testing.T, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	appendTo := func(t *testing.T, name, text string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, name, string(b)+text)
	}
	cold, st := compile(t, translate.Options{})
	if st != "miss" {
		t.Fatalf("cold compilation: %s", st)
	}
	warm, st := compile(t, translate.Options{})
	if st != "hit" {
		t.Fatalf("warm compilation: %s", st)
	}
	if cold.C != warm.C {
		t.Error("warm compilation generated different C")
	}
	if !bytes.Equal(binary(t, cold), binary(t, warm)) {
		t.Error("cold and warm builds differ")
	}
	// a diagnostic position still maps through a cached lowering
	for i, l := range warm.Lowered {
		c := cold.Lowered[i]
		for _, off := range []int{0, len(l.Src) / 3, len(l.Src) / 2, len(l.Src) - 1} {
			g1, i1 := l.GoOffset(off)
			if g2, i2 := c.GoOffset(off); g1 != g2 || i1 != i2 {
				t.Errorf("%s: offset %d maps to %d/%v cached, %d/%v fresh", l.Name, off, g1, i1, g2, i2)
			}
		}
	}
	steps := []struct {
		name   string
		change func(t *testing.T)
		opts   translate.Options
	}{
		{"same mtime, same content", func(t *testing.T) {
			b, _ := os.ReadFile(filepath.Join(src, "main.go"))
			write(t, "main.go", string(b))
		}, translate.Options{}},
		{"edited Go file", func(t *testing.T) { appendTo(t, "counter_go.go", "\n// edited\n") }, translate.Options{}},
		{"edited gbc twin", func(t *testing.T) { appendTo(t, "counter_gbc.go", "\n// edited\n") }, translate.Options{}},
		{"new Go file", func(t *testing.T) { write(t, "extra.go", "package main\n\nfunc extra() int { return 1 }\n") }, translate.Options{}},
		{"removed Go file", func(t *testing.T) { os.Remove(filepath.Join(src, "extra.go")) }, translate.Options{}},
		{"other flags", func(t *testing.T) {}, translate.Options{Clone: true}},
		{"edited go.mod", func(t *testing.T) { appendTo(t, "go.mod", "\n") }, translate.Options{}},
	}
	for _, s := range steps {
		s.change(t)
		_, first := compile(t, s.opts)
		_, second := compile(t, s.opts)
		want := "miss"
		if s.name == "same mtime, same content" {
			want = "hit"
		}
		if first != want || second != "hit" {
			t.Errorf("%s: %s then %s, want %s then hit", s.name, first, second, want)
		}
	}
	t.Run("cli", func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds the gbc command")
		}
		bin := filepath.Join(t.TempDir(), "gbc")
		if out, err := exec.Command("go", "build", "-o", bin, "gbc/cmd/gbc").CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, out)
		}
		var outs [2]string
		for i := range outs {
			cmd := exec.Command(bin, "build", "-x", "-o", filepath.Join(t.TempDir(), "prog"), src)
			cmd.Env = append(os.Environ(), "GBC_CACHE="+filepath.Join(cache, "cli"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("gbc build -x: %v\n%s", err, out)
			}
			outs[i] = string(out)
		}
		if !strings.Contains(outs[0], "lowering cache miss "+src) || !strings.Contains(outs[1], "lowering cache hit  "+src) {
			t.Errorf("gbc build -x traces:\n%s\n---\n%s", outs[0], outs[1])
		}
	})
}
