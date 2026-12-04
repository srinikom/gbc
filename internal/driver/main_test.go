package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain gives the tests a fresh object cache per go test run, shared by
// its builds and never the user's (docs/design/0027-build-cache.md
// decision 4).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gbc-test-cache-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("GBC_CACHE", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// repoRoot is the repository's root directory (the fixture harness, in
// the external test package, has its own).
func repoRoot(t testing.TB) string {
	wd, _ := os.Getwd()
	return filepath.Join(wd, "..", "..")
}
