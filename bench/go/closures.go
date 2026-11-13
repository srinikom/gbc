//go:build ignore

// Callback-heavy workload: quicksort with a comparison closure over
// mutable views, then a fold with a capturing closure and a generator.
// Go equivalent of bench/closures.go.
package main

import "fmt"

func quicksort(m []int, less func(int, int) bool) {
	for len(m) > 1 {
		p := m[len(m)/2]
		i, j := 0, len(m)-1
		for i <= j {
			for less(m[i], p) {
				i++
			}
			for less(p, m[j]) {
				j--
			}
			if i <= j {
				m[i], m[j] = m[j], m[i]
				i++
				j--
			}
		}
		quicksort(m[:j+1], less)
		m = m[i:]
	}
}

func fold(v []int, f func(int)) {
	for i := range v {
		f(v[i])
	}
}

func gen(seed int) func() int {
	x := seed
	return func() int {
		x = (x*1103515245 + 12345) % 2147483648
		return x
	}
}

func main() {
	n := 2000000
	next := gen(42)
	s := make([]int, n)
	for i := range s {
		s[i] = next()
	}
	calls := 0
	quicksort(s[:], func(a, b int) bool {
		calls++
		return a < b
	})
	sum := 0
	fold(s[:], func(x int) { sum = (sum*31 + x) % 1000000007 })
	fmt.Println(sum, calls > n, s[0] <= s[n-1])
}
