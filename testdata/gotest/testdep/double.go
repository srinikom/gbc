// Package testdep's tests import a module that only they require
// (example.com/check): gbc test resolves it as go test does (maintenance,
// 2026-12-04; go list -deps -test for gbc test only).
package testdep

// Double returns twice x.
func Double(x int) int { return 2 * x }
