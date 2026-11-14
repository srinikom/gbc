package main

// Each goroutine has its own panic state (docs/design/0017-scheduler.md):
// workers panic, and their deferred calls park on a channel before they
// recover, so many panics are in flight at once and a goroutine may resume
// on another worker thread; main keeps calling functions meanwhile and
// never sees their panics.

import "fmt"

type Result struct {
	id  int
	msg string
}

func worker(id int, gate <-chan int, out chan<- Result) {
	defer func() {
		v := <-gate // parks with the panic pending
		r := recover()
		out <- Result{id, fmt.Sprint("gate ", v, " recovered: ", r)}
	}()
	if id%2 == 0 {
		panic(fmt.Sprint("even ", id))
	}
	xs := make([]int, id)
	fmt.Println(xs[id]) // index out of range
}

func square(x int) int { return x * x }

func main() {
	const n = 40
	out := make(chan Result)
	var gates []chan int
	for id := 0; id < n; id++ {
		g := make(chan int)
		go worker(id, clone(g), clone(out))
		gates = append(gates, g)
	}
	sum := 0
	for i := 0; i < 100000; i++ {
		sum += square(i % 7)
	}
	fmt.Println("main sum:", sum)
	for i := n - 1; i >= 0; i-- {
		gates[i] <- i * 10
	}
	var msgs [n]string
	for i := 0; i < n; i++ {
		r := <-out
		msgs[r.id] = r.msg
	}
	for id := range msgs {
		fmt.Println(id, msgs[id])
	}
}
