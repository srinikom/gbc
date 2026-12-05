package main

import "testing"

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
