package main

import (
	"slices"
	"strings"
	"testing"

	"gbc/internal/stdscope"
)

// TestOutOfScope: packages GBC will not provide by design (0064) are
// listed with their reason in their own section, never as missing.
func TestOutOfScope(t *testing.T) {
	out := string(render("go0", nil, []string{"math/big", "unique", "unsafe", "weak"}))
	_, notProvided, ok := strings.Cut(out, "## Not provided")
	if !ok {
		t.Fatal("no Not provided section")
	}
	notProvided, _, _ = strings.Cut(notProvided, "## Missing")
	for _, p := range []string{"unique", "unsafe", "weak"} {
		if !strings.Contains(out, "* `"+p+"`: ") {
			t.Errorf("%s is not listed as out of scope by design", p)
		}
		if strings.Contains(notProvided, "`"+p+"`") {
			t.Errorf("%s is listed as not provided", p)
		}
	}
	if !strings.Contains(notProvided, "`math/big`") {
		t.Error("math/big is not listed as not provided")
	}
	if !strings.Contains(out, "* `runtime.SetFinalizer`: ") || !strings.Contains(out, "Out of scope by design: 3 packages; not provided yet: 1.") {
		t.Errorf("summary or members missing:\n%s", out)
	}
}

// TestOutOfScopeAreStd: every package of the table is one of Go's
// public packages (a typo would never match an import).
func TestOutOfScopeAreStd(t *testing.T) {
	std, err := goStd()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range append(append([]stdscope.Entry{}, stdscope.Packages...), stdscope.Compiler...) {
		if !slices.Contains(std, e.Path) {
			t.Errorf("%s is not a public package of Go's standard library", e.Path)
		}
	}
}

// TestStdCoverageUpToDate fails when docs/stdlib-coverage.md is stale
// (compared only under the Go version it was generated with).
func TestStdCoverageUpToDate(t *testing.T) {
	if err := run("../..", true); err != nil {
		t.Fatal(err)
	}
}

func TestRecvName(t *testing.T) {
	for src, want := range map[string]string{
		"T": "T", "*T": "T", "ref[T]": "T", "mut[T[a]]": "T", "T[K, V]": "T",
		"mut[common]": "common", "ref[parser]": "", "own[*T]": "T",
		"ref[T, nil]": "T", "mut[T[a], nil]": "T", "ref[parser, nil]": "",
	} {
		e, err := parseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := recvName(e); got != want {
			t.Errorf("recvName(%s) = %q, want %q", src, got, want)
		}
	}
}

// TestPublic: the library's internal packages (M67) are left out of
// the coverage report, as Go's are.
func TestPublic(t *testing.T) {
	for path, want := range map[string]bool{
		"strings": true, "encoding/base64": true, "internal/byteorder": false,
		"crypto/internal/fips140": false, "net/http/internal": false,
		"vendor/golang.org/x/net": false, "cmd/go": false, "internalx/y": true,
	} {
		if got := public(path); got != want {
			t.Errorf("public(%q) = %v, want %v", path, got, want)
		}
	}
}
