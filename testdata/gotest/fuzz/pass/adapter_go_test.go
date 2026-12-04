//go:build !gbc

package pass

import "testing"

// FuzzSum's Go form; adapter_gbc_test.go is the form GBC code writes.
func FuzzSum(f *testing.F) {
	f.Add([]byte{1, 2, 3}, 6)
	f.Add([]byte("a"), 97)
	f.Fuzz(func(t *testing.T, b []byte, want int) {
		if got := Sum(b); got != want {
			t.Errorf("Sum(%v) = %d, want %d", b, got, want)
		}
	})
}
