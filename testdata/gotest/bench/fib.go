// Package fib is the M52 T7 fixture: benchmarks whose output gbc test
// prints in go test -bench's format (TestGbcTestBench).
package fib

// Fib returns the n-th Fibonacci number.
func Fib(n int) int {
	if n < 2 {
		return n
	}
	return Fib(n-1) + Fib(n-2)
}

// Words returns n words (allocating).
func Words(n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, "w")
	}
	return out
}
