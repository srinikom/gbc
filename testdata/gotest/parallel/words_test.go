package parallel

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Only one top-level parallel test (TestTopFail) and one parallel
// subtest of each test fail or print, and -v runs select tests with one
// parallel subtest each: go test's order of parallel tests that run at
// the same time is not deterministic.

func TestSeqFirst(t *testing.T) {
	t.Log("sequential, first")
}

func TestTopParallel(t *testing.T) {
	t.Log("before Parallel")
	t.Parallel()
	t.Log("after Parallel:", Shout("go"))
}

func TestTopFail(t *testing.T) {
	t.Parallel()
	t.Logf("count %d", Count("a b c"))
	t.Errorf("top-level parallel test failed: %s", Shout("no"))
}

// table-driven parallel subtests: the range variable, Go's tc := tc,
// and a three-clause loop variable
func TestTable(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"hi", "hi", "HI!"},
		{"two words", "a b", "A B!"},
		{"empty", "", "!"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Shout(tc.in); got != tc.want {
				t.Errorf("Shout(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
	for _, tc := range tests {
		tc := tc
		t.Run("copy "+tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Shout(tc.in); got != tc.want {
				t.Errorf("Shout(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
	for i := 0; i < 3; i++ {
		t.Run(fmt.Sprint("count", i), func(t *testing.T) {
			t.Parallel()
			if i < 0 || i > 2 {
				t.Errorf("i = %d", i)
			}
		})
	}
	t.Log("table started")
}

// a failing parallel subtest (Errorf, Fatalf, logs) beside a
// sequential one
func TestFailParallel(t *testing.T) {
	word := "x"
	t.Run("seq", func(t *testing.T) {
		t.Log("sequential subtest of", word)
	})
	t.Run("bad", func(t *testing.T) {
		t.Parallel()
		t.Logf("checking %s", word)
		t.Errorf("Count(%q) = %d", word, Count(word)+1)
		t.Fatalf("stopping %s", Shout(word))
		t.Log("not reached")
	})
	t.Log("parent returns")
}

// Fatal before Parallel: Run returns false at once
func TestFatalBefore(t *testing.T) {
	ok := t.Run("early", func(t *testing.T) {
		t.Fatal("before Parallel")
		t.Parallel()
	})
	t.Log("Run returned", ok)
}

// a parent's cleanups run after its parallel subtests finish
func TestCleanupOrder(t *testing.T) {
	t.Cleanup(func() { fmt.Println("cleanup: parent") })
	t.Run("sub", func(t *testing.T) {
		t.Cleanup(func() { fmt.Println("cleanup: sub") })
		t.Parallel()
		fmt.Println("body: sub")
	})
	fmt.Println("body: parent returns")
}

// Run inside a parallel subtest: sequential and parallel subtests
func TestNested(t *testing.T) {
	t.Run("outer", func(t *testing.T) {
		t.Parallel()
		t.Run("inner seq", func(t *testing.T) {
			t.Log("inner sequential")
		})
		t.Run("inner par", func(t *testing.T) {
			t.Parallel()
			t.Log("inner parallel")
		})
		t.Log("outer returns")
	})
}

// t.Parallel twice panics, as does t.Parallel after t.Setenv
func TestPanics(t *testing.T) {
	t.Run("twice", func(t *testing.T) {
		t.Parallel()
		defer func() {
			t.Errorf("recovered: %v", recover())
		}()
		t.Parallel()
	})
	t.Run("setenv", func(t *testing.T) {
		t.Setenv("GBC_PARALLEL_FIXTURE", "1")
		defer func() {
			t.Errorf("recovered: %v", recover())
		}()
		t.Parallel()
	})
}

// with -parallel 1 no two parallel subtests run at once (selected by
// TestGbcTestParallel, which sets GBC_TEST_PARALLEL1)
func TestLimit(t *testing.T) {
	if os.Getenv("GBC_TEST_PARALLEL1") == "" {
		t.Skip("run by TestGbcTestParallel with -parallel 1")
	}
	slot := make(chan bool, 1)
	for i := 0; i < 4; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			select {
			case slot <- true:
			default:
				t.Errorf("subtest %d runs beside another", i)
				return
			}
			time.Sleep(2 * time.Millisecond)
			<-slot
		})
	}
}

func TestSeqLast(t *testing.T) {
	t.Log("sequential, last")
}
