// gocompat
package main

import "fmt"

// Labeled break/continue, goto and fallthrough (M16): same output as Go.

func search(grid [3][3]int, want int) (int, int) {
	ri, ci := -1, -1
outer:
	for i := 0; i < len(grid); i++ {
		for j, v := range grid[i] {
			if v == want {
				ri, ci = i, j
				break outer
			}
		}
	}
	return ri, ci
}

func skipRows(grid [3][3]int) int {
	n := 0
rows:
	for i := range grid {
		for _, v := range grid[i] {
			if v < 0 {
				continue rows
			}
		}
		n++
	}
	return n
}

func collatz(n int) int {
	steps := 0
again:
	if n == 1 {
		return steps
	}
	if n%2 == 0 {
		n /= 2
	} else {
		n = 3*n + 1
	}
	steps++
	goto again
}

func grade(score int) string {
	s := ""
	switch {
	case score >= 90:
		s += "A"
		fallthrough
	case score >= 80:
		s += "B"
		fallthrough
	case score >= 70:
		s += "C"
	default:
		s += "F"
	}
	return s
}

func firstEven(xs []int) int {
	i := 0
loop:
	if i >= len(xs) {
		goto done
	}
	if xs[i]%2 == 0 {
		return xs[i]
	}
	i++
	goto loop
done:
	return -1
}

func selectLoop() int {
	ch := make(chan int, 3)
	ch <- 1
	ch <- 2
	ch <- 3
	close(ch)
	sum := 0
recv:
	for {
		select {
		case v, ok := <-ch:
			if !ok {
				break recv
			}
			sum += v
		}
	}
	return sum
}

func switchInLoop(xs []int) int {
	n := 0
each:
	for _, x := range xs {
		switch {
		case x == 0:
			continue each
		case x < 0:
			break each
		}
		n += x
	}
	return n
}

func main() {
	grid := [3][3]int{{1, 2, 3}, {4, -5, 6}, {7, 8, 9}}
	r, c := search(grid, 6)
	fmt.Println(r, c)
	r, c = search(grid, 10)
	fmt.Println(r, c)
	fmt.Println(skipRows(grid))
	fmt.Println(collatz(27))
	for _, s := range []int{95, 85, 75, 10} {
		fmt.Println(grade(s))
	}
	fmt.Println(firstEven([]int{1, 3, 8, 5}), firstEven([]int{1}))
	fmt.Println(selectLoop())
	fmt.Println(switchInLoop([]int{1, 0, 2, -1, 5}))
}
