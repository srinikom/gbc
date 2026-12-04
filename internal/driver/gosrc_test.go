package driver_test

import (
	"path/filepath"
	"testing"
)

// TestBuildConstraints builds testdata/gosrc/constraints, a module whose
// root package and local import each have a //go:build gbc file and its
// !gbc twin, plus _linux/_windows, ignore, test and _ files: gbc selects
// files with the gbc tag (0040 decision 5, M47 T2), so the program
// prints "gbc linux gbc" where go run prints "go linux go".
func TestBuildConstraints(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "testdata", "gosrc", "constraints")
	runFixture(t, dir, filepath.Join(dir, "main.go"), dir+".out", false, "")
}
