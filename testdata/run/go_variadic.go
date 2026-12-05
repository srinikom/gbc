// gocompat
package main

// go f(1, 2) of a variadic f (maintenance, 2026-12-04): the goroutine owns
// its arguments, so f's ... parameter becomes an owned slice and the call
// packs its arguments into it, as for any other call of such a function.
// It used to be reported as "too many arguments in call to f".

import "fmt"

func sum(done chan int, xs ...int) {
	t := 0
	for _, x := range xs {
		t += x
	}
	fmt.Println(len(xs), xs)
	done <- t
}

func tagged(done chan int, tag string, xs ...int) {
	fmt.Println(tag, xs)
	done <- len(xs)
}

type greeter struct{ times int }

func (g greeter) greet(done chan int, names ...string) {
	for _, n := range names {
		fmt.Println("hello", n, g.times)
	}
	done <- len(names)
}

func main() {
	done := make(chan int)
	go sum(done, 1, 2)
	fmt.Println(<-done)
	go sum(done)
	fmt.Println(<-done)
	xs := []int{3, 4, 5}
	go sum(done, xs...)
	fmt.Println(<-done)
	go tagged(done, "one", 6)
	fmt.Println(<-done)
	g := greeter{2}
	go g.greet(done, "ann", "bob")
	fmt.Println(<-done)
}
