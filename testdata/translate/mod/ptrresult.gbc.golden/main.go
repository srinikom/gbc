package main

import (
	"fmt"

	"example.com/ptrresult/vec"
)

func main() {
	xs := []int{1, 2, 3}
	*vec.At(mut(xs[:]), 0) = 5
	*vec.At(mut(xs[:]), 2) += 1
	fmt.Println(xs, vec.Sum(xs[:]))
}
