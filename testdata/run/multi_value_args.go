// gocompat
package main

// Multi-value call arguments f(g()) (M22, docs/design/0024-go-compat-gaps.md):
// the results of g are the arguments of f, for functions, methods, function
// values, interface methods, variadic and generic callees, go, defer and fmt.

import "fmt"

func pair() (int, string)     { return 1, "one" }
func two() (int, int)         { return 3, 4 }
func three() (int, int, int)  { return 5, 6, 7 }
func format() (string, int)   { return "format %d\n", 42 }
func words() (string, string) { return "hello", "world" }

func take(n int, s string) { fmt.Println("take", n, s) }

func add(a, b int) int { return a + b }

func sum(xs ...int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func sumFrom(base int, xs ...int) int { return base + sum(xs...) }

func join(a, b string) string { return a + " " + b }

func larger[T int | string](a, b T) T {
	if a > b {
		return a
	}
	return b
}

func count[T any](xs ...T) int { return len(xs) }

type Counter struct{ base int }

func (c Counter) add(a, b int) int { return c.base + a + b }

type Adder interface{ Add(a, b int) int }

type plus struct{ k int }

func (p plus) Add(a, b int) int { return p.k + a + b }

var done = make(chan int)

func worker(a, b int) { done <- a * b }

func show() {
	defer fmt.Println("deferred", 0)
	defer take(pair())
	defer fmt.Println(words())
	fmt.Println("in show")
}

func main() {
	take(pair())
	fmt.Println(add(two()))
	fmt.Println(sum(three()))
	fmt.Println(sum(two()), sumFrom(three()))
	fmt.Println(join(words()))
	fmt.Println(larger(two()), larger(words()), larger[int](two()), count(three()))

	c := Counter{base: 100}
	fmt.Println(c.add(two()))

	var a Adder = &plus{k: 10}
	fmt.Println(a.Add(two()))

	f := func(x, y int) int { return x * y }
	fmt.Println(f(two()))

	fmt.Println(pair())
	fmt.Print(words())
	fmt.Println()
	fmt.Printf(format())
	s := fmt.Sprintln(three())
	fmt.Print(s)
	fmt.Println(fmt.Sprint(pair()), fmt.Sprintf(format()) == "format 42\n")

	go worker(two())
	fmt.Println("worker", <-done)

	show()
}
