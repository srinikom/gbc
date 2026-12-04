// A directory of test files only (as gobyexample's testing example):
// go test names the package after the first test file.
package intmin

import "testing"

func IntMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestIntMin(t *testing.T) {
	if got := IntMin(2, -2); got != -2 {
		t.Errorf("IntMin(2, -2) = %d; want -2", got)
	}
}
