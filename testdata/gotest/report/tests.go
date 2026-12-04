// The testing package's reports (M52 T3): these test functions are run
// by go run (run_go.go: testing.Main) and gbc run (run_gbc.go:
// testing.Main from GBC's standard library), with and without -test.v,
// and must print the same output (durations aside). Messages name the
// line of the t.Log/t.Error call, or of the helper's caller.
package main

import (
	"fmt"
	"os"
	"testing"
)

func checkPositive(t *testing.T, x int) {
	t.Helper()
	if x <= 0 {
		t.Errorf("%d is not positive", x)
	}
}

func TestPass(t *testing.T) {
	t.Log("logged, shown only with -v")
	checkPositive(t, 1)
}

func TestHelper(t *testing.T) {
	t.Log("hello")
	checkPositive(t, -2)
	t.Error("two", "values")
	t.Logf("a\nmultiline\nmessage")
}

func TestSubtests(t *testing.T) {
	t.Cleanup(func() { fmt.Println("cleanup 1") })
	t.Cleanup(func() { fmt.Println("cleanup 2") })
	t.Run("fails", func(t *testing.T) {
		t.Log("in sub")
		t.Fatal("stop")
		t.Log("not reached")
	})
	t.Run("passes", func(t *testing.T) {
		t.Log("fine")
	})
	t.Run("with space", func(t *testing.T) {
		if t.Name() != "TestSubtests/with_space" {
			t.Errorf("name %s", t.Name())
		}
	})
	t.Run("passes", func(t *testing.T) {})
	t.Log("after subtests:", t.Failed())
}

func TestFatalUnwinds(t *testing.T) {
	defer fmt.Println("deferred call runs")
	t.Fatalf("fatal %d", 1)
}

func TestSkip(t *testing.T) {
	t.Skip("later")
}

func TestTempDirAndEnv(t *testing.T) {
	dir := t.TempDir()
	if dir == t.TempDir() {
		t.Error("TempDir returned the same directory twice")
	}
	t.Setenv("GBC_REPORT_TEST", "set")
	t.Run("sees it", func(t *testing.T) {
		checkEnv(t, "set")
	})
}

func checkEnv(t *testing.T, want string) {
	t.Helper()
	if got := os.Getenv("GBC_REPORT_TEST"); got != want {
		t.Errorf("GBC_REPORT_TEST = %q, want %q", got, want)
	}
}

// checkTB reports through the testing.TB interface; t.Helper makes the
// message name its caller's line.
func checkTB(tb testing.TB, ok bool) {
	tb.Helper()
	if !ok {
		tb.Errorf("check failed in %s", tb.Name())
	}
}

// logTB is not a helper: its message names its own line.
func logTB(tb testing.TB) {
	tb.Log("logged through TB")
}

func TestThroughTB(t *testing.T) {
	checkTB(t, true)
	checkTB(t, false)
	logTB(t)
}
