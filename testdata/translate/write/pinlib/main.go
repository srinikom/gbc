package main

import (
	"fmt"

	"example.com/pinlib/stack"
)

func main() {
	var s stack.Stack
	s.Push("a")
	xs := []int{1, 2}
	stack.Scale(xs, 3)
	fmt.Println(s.Len(), stack.Total(xs), stack.Keys(map[string]int{"k": 1}), stack.Count(xs))
}
