package gosrc

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// snapshot records every entry under dir: its path, mode, size, mtime
// and content hash.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		line := fmt.Sprintf("%s %v %d %d", rel, info.Mode(), info.Size(), info.ModTime().UnixNano())
		if !d.IsDir() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			line += fmt.Sprintf(" %x", sha256.Sum256(b))
		}
		lines = append(lines, line)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// TestGoSourceUnchanged (M47 T7): gbc check, build and run of a Go
// package leave its files untouched: same hashes, sizes, modes and
// mtimes, and no file added. The package is read-only while gbc runs, so
// an attempt to write there fails the command instead of passing
// unnoticed.
func TestGoSourceUnchanged(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the gbc command")
	}
	bin := filepath.Join(t.TempDir(), "gbc")
	if out, err := exec.Command("go", "build", "-o", bin, "gbc/cmd/gbc").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	src := filepath.Join(t.TempDir(), "mixed")
	if err := os.CopyFS(src, os.DirFS("../../testdata/gosrc/mixed")); err != nil {
		t.Fatal(err)
	}
	// os.CopyFS keeps no mtimes: fix them in the past, so that a rewrite
	// within the same clock tick still changes them
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			os.Chtimes(p, old, old)
		}
		return err
	})
	setMode := func(file, dir fs.FileMode) {
		filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return os.Chmod(p, dir)
			}
			return os.Chmod(p, file)
		})
	}
	setMode(0o444, 0o555)
	t.Cleanup(func() { setMode(0o644, 0o755) })
	before := snapshot(t, src)

	work := t.TempDir() // the working directory: build output goes here
	env := append(os.Environ(), "GBC_CACHE="+filepath.Join(t.TempDir(), "cache"))
	for _, args := range [][]string{
		{"check", src},
		{"build", "-o", filepath.Join(work, "prog"), src},
		{"build", src}, // default output: base name, in the working directory
		{"run", src},
	} {
		cmd := exec.Command(bin, args...)
		cmd.Dir, cmd.Env = work, env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gbc %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		if args[0] == "run" && string(out) != "9 alpha\n" {
			t.Errorf("gbc %s printed %q", strings.Join(args, " "), out)
		}
		if after := snapshot(t, src); after != before {
			t.Fatalf("gbc %s changed the package:\nbefore:\n%s\nafter:\n%s", strings.Join(args, " "), before, after)
		}
	}
	if _, err := os.Stat(filepath.Join(work, "mixed")); err != nil {
		t.Errorf("gbc build without -o: %v", err)
	}
}
