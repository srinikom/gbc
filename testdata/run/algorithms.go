// gocompat
package main

import "fmt"

func sieve(n int) []int {
	composite := make([]bool, n+1)
	var primes []int
	for i := 2; i <= n; i++ {
		if !composite[i] {
			primes = append(primes, i)
			for j := i * i; j <= n; j += i {
				composite[j] = true
			}
		}
	}
	return primes
}

func quicksort(xs []int) []int {
	if len(xs) <= 1 {
		return xs
	}
	pivot := xs[0]
	var less, more []int
	for i := 1; i < len(xs); i++ {
		if xs[i] < pivot {
			less = append(less, xs[i])
		} else {
			more = append(more, xs[i])
		}
	}
	out := quicksort(less)
	out = append(out, pivot)
	sorted := quicksort(more)
	for i := 0; i < len(sorted); i++ {
		out = append(out, sorted[i])
	}
	return out
}

func matmul(a, b [3][3]int) [3][3]int {
	var c [3][3]int
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				c[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return c
}

func reverse(s string) string {
	var out []byte
	for i := len(s) - 1; i >= 0; i-- {
		out = append(out, s[i])
	}
	return string(out)
}

func collatz(n int) int {
	steps := 0
	for n != 1 {
		if n%2 == 0 {
			n /= 2
		} else {
			n = 3*n + 1
		}
		steps++
	}
	return steps
}

type Stack struct {
	items []string
}

func main() {
	fmt.Println(sieve(50))
	fmt.Println(quicksort([]int{5, 3, 9, 1, 5, 8, 2, 7}))
	id := [3][3]int{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	m := [3][3]int{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}}
	fmt.Println(matmul(m, id), matmul(m, m))
	fmt.Println(reverse("stressed"))
	best, arg := 0, 0
	for i := 1; i < 1000; i++ {
		if c := collatz(i); c > best {
			best, arg = c, i
		}
	}
	fmt.Println(arg, best)
	var st Stack
	st.items = append(st.items, "a")
	st.items = append(st.items, "b")
	fmt.Println(len(st.items), st.items[len(st.items)-1])
}
