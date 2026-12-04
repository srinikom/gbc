package fib

import "testing"

func BenchmarkBroken(b *testing.B) {
	if Fib(3) != 3 {
		b.Errorf("Fib(3) = %d", Fib(3))
	}
}
