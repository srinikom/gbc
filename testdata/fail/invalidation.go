package main

import "fmt"

func main() {
	xs := []int{1, 2, 3}
	first := &xs[0]
	xs = append(xs, 4) // ERROR translate "cannot assign to xs because it is borrowed"
	fmt.Println(*first)

	ys := []int{1, 2}
	for _, y := range ys {
		ys = append(ys, y) // ERROR translate "because it is borrowed"
	}

	zs := []string{"a"}
	e := &zs[0]
	zs[0] = "b" // ERROR translate "cannot assign to zs[_] because it is borrowed"
	fmt.Println(*e)

	ws := []int{1}
	rw := &ws
	ws[0] = 9 // ERROR translate "because it is borrowed"
	fmt.Println(len(*rw))
}
