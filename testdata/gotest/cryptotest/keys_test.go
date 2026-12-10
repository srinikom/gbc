package keys

import (
	"testing"
	"testing/cryptotest"
)

// With the same seed the keys repeat, and they are Go's (-v prints them).
func TestSeed(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 1)
	a := Keys()
	t.Log(a)
	cryptotest.SetGlobalRandom(t, 1)
	if b := Keys(); b != a {
		t.Errorf("seed 1 again: %s", b)
	}
	cryptotest.SetGlobalRandom(t, 2)
	c := Keys()
	t.Log(c)
	if c == a {
		t.Error("seed 2 gave seed 1's keys")
	}
}

// The stream goes on across calls.
func TestStream(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 7)
	a := Keys()
	b := Keys()
	t.Log(a)
	t.Log(b)
	if a == b {
		t.Error("the second keys repeat the first")
	}
}

// A subtest's source ends with the subtest (Go's cleanup restores the
// system source, not the parent's).
func TestSubtest(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 3)
	t.Run("inner", func(t *testing.T) {
		cryptotest.SetGlobalRandom(t, 3)
		t.Log(Keys())
	})
	if Keys() == Keys() {
		t.Error("system source repeated itself")
	}
}

// Without SetGlobalRandom the keys differ.
func TestSystem(t *testing.T) {
	if Keys() == Keys() {
		t.Error("system source repeated itself")
	}
}

// SetGlobalRandom and Parallel do not mix (Go's panics).
func TestParallel(t *testing.T) {
	t.Run("after", func(t *testing.T) {
		cryptotest.SetGlobalRandom(t, 1)
		defer func() {
			t.Log("recovered:", recover())
		}()
		t.Parallel()
	})
	t.Run("in parallel", func(t *testing.T) {
		t.Parallel()
		defer func() {
			t.Log("recovered:", recover())
		}()
		cryptotest.SetGlobalRandom(t, 1)
	})
}
