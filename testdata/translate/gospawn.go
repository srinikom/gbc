// go f(x) with f's parameters only read (M37): the goroutine owns its
// arguments, so f keeps owned parameters instead of borrowing them.
package main

import "fmt"

type job struct {
	name  string
	steps []int
}

func work(from string, j job, done chan string) {
	sum := 0
	for _, s := range j.steps {
		sum += s
	}
	done <- fmt.Sprintf("%s: %s %d", from, j.name, sum)
}

func main() {
	done := make(chan string)
	go work("goroutine", job{name: "a", steps: []int{1, 2, 3}}, done)
	fmt.Println(<-done)
	j := job{name: "b", steps: []int{4, 5}}
	go work("again", j, done)
	fmt.Println(<-done)
}
