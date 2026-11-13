package main

import "fmt"

func sum(xs ref[[]int]) int {
	s := 0
	for _, x := range *xs {
		s += x
	}
	return s
}

func double(xs mut[[]int]) {
	for i := range *xs {
		(*xs)[i] *= 2
	}
}

func build(n int) []int {
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, i*i)
	}
	return out
}

func main() {
	xs := build(6)
	fmt.Println(xs, len(xs), sum(&xs))
	double(mut(xs))
	fmt.Println(xs)
	grid := make([][]int, 3)
	for i := range grid {
		grid[i] = make([]int, 3)
		for j := range grid[i] {
			grid[i][j] = i * j
		}
	}
	fmt.Println(grid)
	names := []string{}
	for i := 0; i < 4; i++ {
		names = append(names, fmt.Sprintf("n%d", i))
	}
	names[1] = "replaced"
	fmt.Println(names, len(names))
	var empty []int
	fmt.Println(empty == nil, len(empty))
	empty = append(empty, 7, 8, 9)
	fmt.Println(empty, empty != nil)
	first := &xs[0]
	fmt.Println(*first)
	matrix := [2][2]int{{1, 2}, {3, 4}}
	matrix[1][0] = 30
	fmt.Println(matrix)
}
