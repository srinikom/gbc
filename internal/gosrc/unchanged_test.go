package gosrc

import (
	"archive/zip"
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
		if args[0] == "run" && string(out) != "9 alpha\ntrue\n" {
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

// TestGoSourceUnchangedModCache (M50 T3): a dependency in the module
// cache is read, never written. A file proxy serves example.com/greet
// v1.2.0 (testdata/gosrc/deps/greet); go mod tidy puts it in a fresh
// GOMODCACHE; gbc check, build and run of a program requiring it (no
// replace) leave the module cache's files as they were (the go command
// makes them read-only, so a write would fail).
func TestGoSourceUnchangedModCache(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the gbc command")
	}
	bin := filepath.Join(t.TempDir(), "gbc")
	if out, err := exec.Command("go", "build", "-o", bin, "gbc/cmd/gbc").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	tmp := t.TempDir()
	proxy := filepath.Join(tmp, "proxy", "example.com", "greet", "@v")
	modcache := filepath.Join(tmp, "modcache")
	t.Cleanup(func() {
		filepath.WalkDir(modcache, func(p string, d fs.DirEntry, err error) error {
			if err == nil {
				os.Chmod(p, 0o755)
			}
			return nil
		})
	})
	if err := os.MkdirAll(proxy, 0o755); err != nil {
		t.Fatal(err)
	}
	const greet = "../../testdata/gosrc/deps/greet"
	gomod, _ := os.ReadFile(filepath.Join(greet, "go.mod"))
	os.WriteFile(filepath.Join(proxy, "list"), []byte("v1.2.0\n"), 0o644)
	os.WriteFile(filepath.Join(proxy, "v1.2.0.info"), []byte(`{"Version":"v1.2.0","Time":"2026-01-02T03:04:05Z"}`), 0o644)
	os.WriteFile(filepath.Join(proxy, "v1.2.0.mod"), gomod, 0o644)
	writeModZip(t, filepath.Join(proxy, "v1.2.0.zip"), greet, "example.com/greet@v1.2.0/")

	app := filepath.Join(tmp, "app")
	os.MkdirAll(app, 0o755)
	mainSrc, _ := os.ReadFile("../../testdata/gosrc/deps/app/main.go")
	os.WriteFile(filepath.Join(app, "main.go"), mainSrc, 0o644)
	os.WriteFile(filepath.Join(app, "go.mod"), []byte("module example.com/app\n\ngo 1.26\n\nrequire example.com/greet v1.2.0\n"), 0o644)
	env := func() []string {
		return append(os.Environ(), "GOMODCACHE="+modcache, "GOWORK=off", "GOFLAGS=")
	}
	tidy := exec.Command("go", "mod", "tidy")
	tidy.Dir = app
	tidy.Env = append(env(), "GOPROXY=file://"+filepath.Join(tmp, "proxy"), "GOSUMDB=off")
	if out, err := tidy.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, out)
	}
	dep := filepath.Join(modcache, "example.com", "greet@v1.2.0")
	before := snapshot(t, dep)

	work := t.TempDir()
	for _, args := range [][]string{
		{"check", app},
		{"build", "-o", filepath.Join(work, "prog"), app},
		{"run", app},
	} {
		cmd := exec.Command(bin, args...)
		cmd.Dir = work
		cmd.Env = append(env(), "GBC_CACHE="+filepath.Join(tmp, "gbccache"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gbc %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		if args[0] == "run" && string(out) != "hello, Ada and Grace\n1 2\n" {
			t.Errorf("gbc run printed %q", out)
		}
		if after := snapshot(t, dep); after != before {
			t.Fatalf("gbc %s changed the module cache:\nbefore:\n%s\nafter:\n%s", strings.Join(args, " "), before, after)
		}
	}
}

// writeModZip writes a module zip of dir's files under prefix.
func writeModZip(t *testing.T, file, dir, prefix string) {
	t.Helper()
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		w, err := zw.Create(prefix + filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}
