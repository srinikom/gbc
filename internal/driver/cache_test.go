package driver

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Object cache (docs/design/0027-build-cache.md decisions 3 and 4).

// TestCacheKey: the key changes with the unit's C source, the compiler's
// path and version output, and every compile argument (each flag that
// changes code is one of them); the same inputs give the same key.
func TestCacheKey(t *testing.T) {
	src, path, ver := "int x;", "/usr/bin/cc", "cc 13.2"
	args := []string{"-DGBC_LEAKCHECK", "-O2", "-std=gnu11", "-fsanitize=address", "-pthread", "-DGBC_SCHED_THREADS", "-DGBC_PANIC_ABORT", "-DGBC_STACK_SIZE=524288", "00_rt.c"}
	base := cacheKey(src, path, ver, args)
	if cacheKey(src, path, ver, append([]string{}, args...)) != base {
		t.Fatal("same inputs, different keys")
	}
	seen := map[string]string{base: "base"}
	check := func(what, k string) {
		t.Helper()
		if prev, ok := seen[k]; ok {
			t.Errorf("%s: same key as %s", what, prev)
		}
		seen[k] = what
	}
	check("source", cacheKey("int y;", path, ver, args))
	check("compiler path", cacheKey(src, "/opt/gcc/bin/cc", ver, args))
	check("compiler version", cacheKey(src, path, "cc 14.1", args))
	for i := range args {
		mod := append([]string{}, args...)
		mod = append(mod[:i], mod[i+1:]...)
		check("without "+args[i], cacheKey(src, path, ver, mod))
	}
	check("-O0", cacheKey(src, path, ver, append([]string{"-O0"}, args[2:]...)))
	// length prefixes: moving text between fields changes the key
	check("shifted", cacheKey(src+"/usr", "/bin/cc", ver, args))
}

// TestCacheCorrupt: a truncated or altered entry is a miss, and the next
// put replaces it.
func TestCacheCorrupt(t *testing.T) {
	c := &objCache{dir: t.TempDir()}
	obj := filepath.Join(t.TempDir(), "u.o")
	data := bytes.Repeat([]byte("object bytes "), 100)
	if err := os.WriteFile(obj, data, 0o644); err != nil {
		t.Fatal(err)
	}
	key := cacheKey("src", "cc", "v", nil)
	dst := filepath.Join(t.TempDir(), "out.o")
	if c.get(key, dst) {
		t.Fatal("hit in an empty cache")
	}
	c.put(key, obj)
	if !c.get(key, dst) {
		t.Fatal("miss after put")
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, data) {
		t.Fatal("hit returned different bytes")
	}
	entry := c.path(key)
	stored, _ := os.ReadFile(entry)
	for name, bad := range map[string][]byte{
		"truncated": stored[:len(stored)/2],
		"altered":   append(append([]byte{}, stored[:10]...), append([]byte{stored[10] ^ 1}, stored[11:]...)...),
		"empty":     {},
	} {
		if err := os.WriteFile(entry, bad, 0o644); err != nil {
			t.Fatal(err)
		}
		if c.get(key, dst) {
			t.Errorf("%s entry: hit", name)
		}
	}
	c.put(key, obj)
	if !c.get(key, dst) {
		t.Fatal("miss after replacing a corrupt entry")
	}
	if names, _ := filepath.Glob(filepath.Join(c.dir, "*", "tmp-*")); len(names) > 0 {
		t.Errorf("temporary files left: %v", names)
	}
}

// TestCacheBuilds: two builds sharing an empty cache at the same time both
// succeed; a later build hits for every runtime and standard-library unit
// (-x trace); and builds with a cold cache, a warm cache and no cache are
// byte-identical binaries.
func TestCacheBuilds(t *testing.T) {
	res := CompilePaths([]string{filepath.Join(repoRoot(t), "bench", "textproc.go")})
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	cache := t.TempDir()
	dir := t.TempDir()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = BuildBinary(res.Out, filepath.Join(dir, []string{"a", "b"}[i]), BuildOptions{Opt: "-O0", Cache: cache})
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var trace strings.Builder
	if err := BuildBinary(res.Out, filepath.Join(dir, "c"), BuildOptions{Opt: "-O0", Cache: cache, Trace: &trace}); err != nil {
		t.Fatal(err)
	}
	if err := BuildBinary(res.Out, filepath.Join(dir, "d"), BuildOptions{Opt: "-O0", Cache: "off"}); err != nil {
		t.Fatal(err)
	}
	cached := 0
	for _, u := range res.Out.Units {
		if u.Runtime || u.Std {
			cached++
			if !strings.Contains(trace.String(), "cache hit  "+u.Name+" ") {
				t.Errorf("no cache hit for unit %s:\n%s", u.Name, trace.String())
			}
		}
	}
	if cached == 0 || strings.Contains(trace.String(), "cache miss") {
		t.Errorf("want only hits for %d units:\n%s", cached, trace.String())
	}
	a, _ := os.ReadFile(filepath.Join(dir, "a"))
	for _, n := range []string{"b", "c", "d"} {
		if b, _ := os.ReadFile(filepath.Join(dir, n)); !bytes.Equal(a, b) {
			t.Errorf("build %s differs from build a", n)
		}
	}
}

// TestEmbedCacheInvalidation: //go:embed contents are part of the
// package's C source (docs/design/0036-files-processes.md decision 3), so
// changing an embedded file changes the build, while the runtime and
// standard-library units still come from the cache
// (docs/design/0027-build-cache.md).
func TestEmbedCacheInvalidation(t *testing.T) {
	src := t.TempDir()
	main := filepath.Join(src, "main.go")
	data := filepath.Join(src, "data", "msg.txt")
	os.MkdirAll(filepath.Dir(data), 0o755)
	os.WriteFile(main, []byte(`package main

import (
	"embed"
	"fmt"
)

//go:embed data/msg.txt
var msg string

//go:embed data
var dir embed.FS

func main() {
	b, err := dir.ReadFile(&"data/msg.txt")
	fmt.Print(msg, string(b), err, "\n")
}
`), 0o644)
	cache, out := t.TempDir(), t.TempDir()
	build := func(content, exe string) (string, string) {
		t.Helper()
		if err := os.WriteFile(data, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		res := CompilePaths([]string{main})
		if !res.OK() {
			t.Fatalf("compile errors:\n%s", res.Diags.String())
		}
		var trace strings.Builder
		if err := BuildBinary(res.Out, filepath.Join(out, exe), BuildOptions{Opt: "-O0", Cache: cache, Trace: &trace}); err != nil {
			t.Fatal(err)
		}
		got, err := exec.Command(filepath.Join(out, exe)).Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(got), trace.String()
	}
	got, _ := build("one\n", "a")
	if got != "one\none\n<nil>\n" {
		t.Fatalf("first build printed %q", got)
	}
	got, trace := build("two!\n", "b")
	if got != "two!\ntwo!\n<nil>\n" {
		t.Errorf("after changing the embedded file the build printed %q", got)
	}
	if !strings.Contains(trace, "cache hit  gbc/runtime/rt_1.c ") || !strings.Contains(trace, "cache hit  std/embed/embed.c ") {
		t.Errorf("second build did not reuse the cached runtime and embed units:\n%s", trace)
	}
}

// TestTestCacheDir (maintenance, 2026-12-11): the driver tests use a
// persistent test-only cache, <user cache dir>/gbc-test, never the user's
// gbc cache; GBC_TEST_CACHE names another directory, and "fresh" gives a
// new temporary one per run (0027 decision 4).
func TestTestCacheDir(t *testing.T) {
	user := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", user)
	t.Setenv("HOME", user)
	dir, fresh, err := testCacheDir("")
	if err != nil || fresh || dir != filepath.Join(user, "gbc-test") {
		t.Errorf(`testCacheDir("") = %q, %v, %v; want %q, persistent`, dir, fresh, err, filepath.Join(user, "gbc-test"))
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Errorf("persistent cache directory not created: %v", err)
	}
	other := filepath.Join(t.TempDir(), "c")
	if dir, fresh, err := testCacheDir(other); err != nil || fresh || dir != other {
		t.Errorf("testCacheDir(%q) = %q, %v, %v", other, dir, fresh, err)
	}
	a, freshA, errA := testCacheDir("fresh")
	b, _, errB := testCacheDir("fresh")
	defer os.RemoveAll(a)
	defer os.RemoveAll(b)
	if errA != nil || errB != nil || !freshA || a == b || strings.HasPrefix(a, user) {
		t.Errorf(`testCacheDir("fresh") = %q, %q (%v, %v, %v); want two new temporary directories`, a, b, freshA, errA, errB)
	}
}

// TestTrimCache (maintenance, 2026-12-11): a trim removes the entries not
// used for the maximum age, keeps the others and the ones a hit
// refreshed, and runs at most once per interval.
func TestTrimCache(t *testing.T) {
	dir := t.TempDir()
	c := &objCache{dir: dir}
	obj := filepath.Join(t.TempDir(), "u.o")
	if err := os.WriteFile(obj, []byte("object"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldKey, hitKey, newKey := cacheKey("old", "cc", "v", nil), cacheKey("hit", "cc", "v", nil), cacheKey("new", "cc", "v", nil)
	for _, k := range []string{oldKey, hitKey, newKey} {
		c.put(k, obj)
	}
	lowered := filepath.Join(dir, "lowered", "ab", "abc")
	os.MkdirAll(filepath.Dir(lowered), 0o755)
	os.WriteFile(lowered, []byte("x"), 0o644)
	week, day := 7*24*time.Hour, 24*time.Hour
	now := time.Now()
	old := now.Add(-8 * day)
	for _, p := range []string{c.path(oldKey), c.path(hitKey), lowered} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if !c.get(hitKey, filepath.Join(t.TempDir(), "out.o")) {
		t.Fatal("miss")
	}
	if err := TrimCache(dir, week, day, now); err != nil {
		t.Fatal(err)
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if exists(c.path(oldKey)) || exists(lowered) {
		t.Error("unused entries older than the maximum age kept")
	}
	if !exists(c.path(hitKey)) || !exists(c.path(newKey)) {
		t.Error("recent or recently hit entries removed")
	}
	// within the interval a second trim does nothing
	os.Chtimes(c.path(newKey), old, old)
	if err := TrimCache(dir, week, day, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !exists(c.path(newKey)) {
		t.Error("trim ran again within the interval")
	}
	if err := TrimCache(dir, week, day, now.Add(25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if exists(c.path(newKey)) {
		t.Error("trim after the interval kept an old entry")
	}
}
