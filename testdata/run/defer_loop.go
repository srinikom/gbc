// gocompat
package main

import (
	"errors"
	"fmt"
)

// Deferred calls in loops (docs/design/0022-defer-loops.md): one LIFO
// across all defer statements, arguments evaluated at the defer, early
// returns, break/continue, nested loops, goto loops, panics in the middle
// of a loop, function values, and named results changed by deferred calls.

func basic(n int) {
	defer fmt.Println("registered first, runs last")
	for i := 0; i < n; i++ {
		defer fmt.Println("loop", i, i*i)
	}
	defer fmt.Println("after the loop, runs first")
	fmt.Println("basic body")
}

func early(n int) int {
	for i := 0; i < n; i++ {
		defer fmt.Println("early", i)
		if i == 2 {
			return i * 10
		}
	}
	return -1
}

func controls() {
	for i := 0; i < 6; i++ {
		if i%2 == 1 {
			continue
		}
		if i == 4 {
			break
		}
		defer fmt.Println("even", i)
	}
outer:
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if j > i {
				continue outer
			}
			defer fmt.Println("pair", i, j)
		}
	}
}

func gotoLoop() {
	i := 0
again:
	if i < 3 {
		defer fmt.Println("goto", i)
		i++
		goto again
	}
	fmt.Println("gotoLoop body")
}

func rangeDefers(xs []int) (out string) {
	for i, x := range xs {
		defer func(i, x int) {
			out += fmt.Sprintf("%d:%d ", i, x)
		}(i, x)
	}
	return "result: "
}

func sum(xs []int) (total int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	for i := 0; i <= len(xs); i++ {
		defer func(k int) { total += k }(i)
		total += xs[i] // panics when i == len(xs)
	}
	return total, nil
}

func hello(name string) { fmt.Println("hello", name) }

func values() {
	for i := 0; i < 2; i++ {
		// a deferred function value is moved into the deferred call
		greet := func(s string) { fmt.Println("greet", s) }
		defer greet(fmt.Sprint("v", i))
		defer hello(fmt.Sprint("h", i))
	}
}

func attempts(n int) (err error) {
	for i := 0; i < n; i++ {
		defer func(i int) {
			if err == nil {
				err = errors.New(fmt.Sprint("first deferred error from attempt ", i))
			}
		}(i)
	}
	return nil
}

func boom(i int) {
	fmt.Println("deferred", i)
	if i == 1 {
		panic(fmt.Sprint("boom in deferred ", i))
	}
}

// A deferred call that panics: the remaining recorded calls still run.
func panicInDeferred() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	for i := 0; i < 3; i++ {
		defer boom(i)
	}
	return nil
}

func main() {
	basic(3)
	fmt.Println("---")
	fmt.Println(early(5))
	fmt.Println("---")
	controls()
	fmt.Println("---")
	gotoLoop()
	fmt.Println("---")
	fmt.Println(rangeDefers([]int{7, 8, 9}))
	fmt.Println("---")
	t, err := sum([]int{1, 2, 3})
	fmt.Println(t, err)
	fmt.Println("---")
	values()
	fmt.Println("---")
	fmt.Println(attempts(3))
	fmt.Println(attempts(0))
	inner := func() {
		for i := 0; i < 2; i++ {
			defer fmt.Println("in a literal", i)
		}
	}
	inner()
	fmt.Println(panicInDeferred())
}
