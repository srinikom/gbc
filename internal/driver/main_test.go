package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMain points the tests' builds at the test-only object cache, never
// the user's (docs/design/0027-build-cache.md decision 4, amended
// 2026-12-11): a persistent directory shared by every go test run, or a
// fresh one per run with GBC_TEST_CACHE=fresh.
func TestMain(m *testing.M) {
	dir, fresh, err := testCacheDir(os.Getenv("GBC_TEST_CACHE"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !fresh {
		// a failed trim only leaves old entries
		TrimCache(dir, 7*24*time.Hour, 24*time.Hour, time.Now())
	}
	os.Setenv("GBC_CACHE", dir)
	code := m.Run()
	if fresh {
		os.RemoveAll(dir)
	}
	os.Exit(code)
}

// testCacheDir returns the driver tests' object cache for the
// GBC_TEST_CACHE setting: "" for <user cache dir>/gbc-test (a fresh
// directory if there is no user cache directory), "fresh" for a new
// temporary directory the caller removes (fresh is true), otherwise the
// directory named.
func testCacheDir(setting string) (dir string, fresh bool, err error) {
	switch setting {
	case "fresh":
	case "":
		if d, err := os.UserCacheDir(); err == nil {
			dir := filepath.Join(d, "gbc-test")
			return dir, false, os.MkdirAll(dir, 0o755)
		}
	default:
		return setting, false, os.MkdirAll(setting, 0o755)
	}
	dir, err = os.MkdirTemp("", "gbc-test-cache-")
	return dir, true, err
}

// repoRoot is the repository's root directory (the fixture harness, in
// the external test package, has its own).
func repoRoot(t testing.TB) string {
	wd, _ := os.Getwd()
	return filepath.Join(wd, "..", "..")
}
