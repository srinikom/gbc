package fib

import "testing"

func TestFib(t *testing.T) {
	if Fib(10) != 55 {
		t.Error("Fib(10)")
	}
}

func BenchmarkFib(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Fib(15)
	}
}

func BenchmarkFibLoop(b *testing.B) {
	n := 15
	for b.Loop() {
		Fib(n)
	}
}

func BenchmarkWords(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Words(8)
	}
}

func BenchmarkBytes(b *testing.B) {
	b.SetBytes(1024)
	buf := make([]byte, 1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range buf {
			buf[j]++
		}
	}
}

func BenchmarkSizes(b *testing.B) {
	for _, n := range []int{5, 10} {
		b.Run(fibName(n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Fib(n)
			}
		})
	}
}

func fibName(n int) string {
	if n == 5 {
		return "fib 5"
	}
	return "fib10"
}

func BenchmarkLogs(b *testing.B) {
	b.Log("setting up")
	for i := 0; i < b.N; i++ {
		Fib(5)
	}
}

func BenchmarkSkipped(b *testing.B) {
	b.Skip("not today")
}
