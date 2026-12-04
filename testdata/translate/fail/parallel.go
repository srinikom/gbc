package main

// Parallel subtests whose captures GBC cannot give them as Go shares
// them (M52 T6, 0040 "Parallel tests"): a t.Run literal that calls
// t.Parallel becomes an owning closure, which runs after the parent's
// test function returns and owns what it captures (moved, or copied
// when the copy is not observable). Go's subtest shares the variables
// with the parent instead.

import (
	"fmt"
	"testing"
)

type pair struct {
	name string
	xs   []int
}

//gbc:shared
type node struct{ n int }

func TestUsedAfter(t *testing.T) {
	xs := []int{1, 2}
	t.Run("a", func(t *testing.T) {
		t.Parallel()
		_ = len(xs) // CANNOT "the parallel subtest captures xs, which is used after t.Run (line 29): a parallel subtest owns its captures"
	})
	fmt.Println(xs)
}

func TestChangedAfter(t *testing.T) {
	n := 1
	t.Run("a", func(t *testing.T) {
		t.Parallel()
		_ = n // CANNOT "the parallel subtest captures n, which is changed after t.Run (line 38)"
	})
	n = 2
	fmt.Println(n)
}

func TestChangedInside(t *testing.T) {
	s := "a"
	t.Run("a", func(t *testing.T) {
		s = "b" // CANNOT "the parallel subtest changes s, which is used after t.Run (line 48)"
		t.Parallel()
	})
	fmt.Println(s)
}

func TestLoopCapture(t *testing.T) {
	xs := []int{1}
	for i := 0; i < 2; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			_ = xs[0] // CANNOT "captured again by the next iteration of the loop at line 53"
		})
	}
}

func TestRangeShared(t *testing.T) {
	for _, p := range []pair{{"a", []int{1}}} {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			_ = p.xs // CANNOT "the parallel subtest captures p, a copy of an element of"
		})
	}
}

func TestParentT(t *testing.T) {
	t.Run("a", func(st *testing.T) {
		st.Parallel()
		t.Log("parent") // CANNOT "the parallel subtest uses t, its parent test's *testing.T"
	})
}

func TestNotSend(t *testing.T) {
	p := &node{1}
	t.Run("a", func(t *testing.T) {
		t.Parallel()
		_ = p.n // CANNOT "rc handles are not thread-safe"
	})
}

func TestFuncValue(t *testing.T) {
	f := func(t *testing.T) { t.Parallel() }
	t.Run("a", f) // CANNOT "f calls t.Parallel: pass the function literal to t.Run directly"
}

func main() { fmt.Println("parallel") }
