//go:build ignore

package main

import "fmt"

// M20 (docs/design/0022-defer-loops.md): deferred calls in a loop use a
// run-time list per call; static defers keep their flags. Same source
// for GBC and Go.

func withLoop(n int) (sum int) {
	for i := 0; i < n; i++ {
		defer func(k int) { sum += k }(i)
	}
	return 0
}

func static3() (sum int) {
	defer func(k int) { sum += k }(1)
	defer func(k int) { sum += k }(2)
	defer func(k int) { sum += k }(3)
	return 0
}

func main() {
	total := 0
	for r := 0; r < 1000000; r++ {
		total += withLoop(16)
	}
	fmt.Println("loop defers:", total)
	total = 0
	for r := 0; r < 5000000; r++ {
		total += static3()
	}
	fmt.Println("static defers:", total)
}
