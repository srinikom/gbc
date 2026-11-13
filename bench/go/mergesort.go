//go:build ignore

// Top-down merge sort of 2M pseudo-random ints using sub-slices.
// Go equivalent of bench/mergesort.go (views become plain sub-slices).
package main

import "fmt"

func mergeSort(m []int, buf []int) {
	n := len(m)
	if n < 2 {
		return
	}
	mid := n / 2
	mergeSort(m[:mid], buf[:mid])
	mergeSort(m[mid:], buf[mid:])
	i, j, k := 0, mid, 0
	for i < mid && j < n {
		if m[i] <= m[j] {
			buf[k] = m[i]
			i++
		} else {
			buf[k] = m[j]
			j++
		}
		k++
	}
	for i < mid {
		buf[k] = m[i]
		i++
		k++
	}
	for j < n {
		buf[k] = m[j]
		j++
		k++
	}
	copy(m, buf[:n])
}

func main() {
	n := 2000000
	s := make([]int, n)
	x := 12345
	for i := range s {
		x = (x*1103515245 + 12345) % 2147483648
		s[i] = x
	}
	buf := make([]int, n)
	for round := 0; round < 3; round++ {
		mergeSort(s[:], buf[:])
		for i := range s {
			s[i] = s[i] ^ (i * 7919)
		}
	}
	sum := 0
	for i := 0; i < n; i += 1000 {
		sum = (sum*31 + s[i]) % 1000000007
	}
	fmt.Println(sum)
}
