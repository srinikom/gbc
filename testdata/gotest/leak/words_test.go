package words

import (
	"os"
	"testing"
)

// Allocations a test frees, and those the testing package keeps for the
// report (messages, subtests, temporary directories, cleanups), are not
// leaks.
func TestClean(t *testing.T) {
	m := Count("a b a c")
	if m["a"] != 2 {
		t.Errorf("Count: %d", m["a"])
	}
	up := Upper("x y")
	t.Log("upper:", len(up), up[0])
}

func TestSub(t *testing.T) {
	for _, s := range []string{"one two", "three"} {
		t.Run(s, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(dir+"/f", []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("LEAK_FIXTURE", s)
			t.Cleanup(func() { _ = Count("cleaned up") })
			t.Logf("%d words", len(Upper(s)))
		})
	}
}

func TestFatal(t *testing.T) {
	words := Upper("stop here")
	if len(words) == 2 {
		t.Fatalf("stopped with %d words", len(words))
	}
	t.Log("not reached")
}

func TestSkip(t *testing.T) {
	_ = Count("x")
	t.Skip("skipped after allocating")
}
