//go:build gbc

package parallel

import "testing"

// TestOwned written in GBC: a parallel subtest is started by
// T.RunOwned with an owning closure, which owns its captures (moved,
// Copy values copied) and runs on its own goroutine; T.Run's borrowing
// closure cannot call Parallel (0040 "Parallel tests").
func TestOwned(t mut[testing.T]) {
	word := "owned"
	n := 2
	t.Run(&"borrowing", func(t mut[testing.T]) {
		if n != 2 {
			t.Errorf(&"n = %d", n)
		}
	})
	t.RunOwned("parallel", &func(t mut[testing.T]) {
		t.Parallel()
		if word != "owned" || n != 2 {
			t.Errorf(&"%s %d", clone(word), n)
		}
	})
	if n != 2 {
		t.Errorf(&"n = %d", n)
	}
}
