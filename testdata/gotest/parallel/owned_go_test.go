//go:build !gbc

package parallel

import "testing"

// TestOwned's Go form; owned_gbc_test.go is the form GBC code writes.
func TestOwned(t *testing.T) {
	word := "owned"
	n := 2
	t.Run("borrowing", func(t *testing.T) {
		if n != 2 {
			t.Errorf("n = %d", n)
		}
	})
	t.Run("parallel", func(t *testing.T) {
		t.Parallel()
		if word != "owned" || n != 2 {
			t.Errorf("%s %d", word, n)
		}
	})
	if n != 2 {
		t.Errorf("n = %d", n)
	}
}
