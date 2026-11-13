//go:build ignore

// Map workload: integer keys (insert, lookup, delete, reinsert, iterate)
// and word counting with string keys. Same source for GBC and Go.
package main

import "fmt"

func ints(n int) int {
	m := make(map[int]int)
	x := 12345
	for i := 0; i < n; i++ {
		x = (x*1103515245 + 12345) % 2147483648
		m[x%(n*2)] += i
	}
	hits := 0
	for i := 0; i < n*2; i++ {
		if _, ok := m[i]; ok {
			hits++
		}
	}
	for i := 0; i < n*2; i += 2 {
		delete(m, i)
	}
	for i := 0; i < n; i += 3 {
		m[i] = i
	}
	sum := 0
	for k, v := range m {
		sum += k ^ v
	}
	return hits + len(m) + sum%1000003
}

func words(n int) int {
	counts := map[string]int{}
	x := 7
	for i := 0; i < n; i++ {
		x = (x*1103515245 + 12345) % 2147483648
		l := 1 + x%4
		w := ""
		y := x
		for j := 0; j < l; j++ {
			w += string(rune('a' + y%12))
			y /= 12
		}
		counts[w]++
	}
	total := 0
	for k, v := range counts {
		total += len(k) * v
	}
	return total*1000 + len(counts)
}

func main() {
	fmt.Println(ints(1000000))
	fmt.Println(words(1000000))
}
