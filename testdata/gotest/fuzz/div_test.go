package div

import "testing"

func TestDivide(t *testing.T) {
	if Divide(6, 3) != 2 {
		t.Error("Divide")
	}
}

// Seeds that pass, fail and skip; testdata/fuzz/FuzzDivide/zero fails.
func FuzzDivide(f *testing.F) {
	f.Add(10, 2)
	f.Add(1, 0)
	f.Add(-4, 2)
	f.Add(7, 7)
	f.Fuzz(func(t *testing.T, a, b int) {
		if b == 0 {
			t.Fatalf("division by zero: %d/%d", a, b)
		}
		if a == b {
			t.Skip("equal operands")
		}
		q := Divide(a, b)
		if q < 0 {
			t.Errorf("negative quotient %d", q)
		}
		t.Logf("%d/%d = %d", a, b, q)
	})
}

// testdata/fuzz/FuzzMalformed/bad is not a corpus file: the target
// fails before running any seed.
func FuzzMalformed(f *testing.F) {
	f.Add("ok")
	f.Fuzz(func(t *testing.T, s string) {
		t.Log(s)
	})
}

// A seed of the wrong type fails the target.
func FuzzMismatch(f *testing.F) {
	f.Add("one")
	f.Add(2)
	f.Fuzz(func(t *testing.T, s string) {
		t.Log(s)
	})
}

// A seed with the wrong number of values fails the target.
func FuzzCount(f *testing.F) {
	f.Add(1, 2)
	f.Fuzz(func(t *testing.T, n int) {
		t.Log(n)
	})
}

// A target that fails before f.Fuzz runs no seed.
func FuzzEarlyFail(f *testing.F) {
	f.Add(true)
	f.Error("failed before Fuzz")
	f.Fuzz(func(t *testing.T, b bool) {
		t.Log(b)
	})
}
