package main

// Channel ownership (docs/design/0010-concurrency.md): handles are moved
// and cloned explicitly, values move through channels, goroutines own
// their arguments, values still buffered when the last handle is
// destroyed are destroyed, and the send values of select cases that are
// not chosen are destroyed.

import (
	"fmt"
	"sync"
)

type Job struct {
	ID   int
	Name string
}

type Token struct{ id int }

func (t mut[Token]) Drop() { fmt.Println("drop token", t.id) }

func worker(id int, jobs <-chan Job, results chan<- int) {
	for j := range jobs {
		results <- j.ID * j.ID
	}
}

// generator owns out and closes it when done
func generator(n int, out chan<- int) {
	for i := 1; i <= n; i++ {
		out <- i
	}
	close(out)
}

func squarer(in <-chan int, out chan<- int) {
	for v := range in {
		out <- v * v
	}
	close(out)
}

func pipeline() {
	a := make(chan int)
	b := make(chan int)
	go generator(5, clone(a))
	go squarer(a, clone(b))
	total := 0
	for v := range b {
		total += v
	}
	fmt.Println("pipeline:", total)
}

func pool() {
	jobs := make(chan Job, 4)
	results := make(chan int)
	for w := 0; w < 3; w++ {
		go worker(w, clone(jobs), clone(results))
	}
	go func() {
		for i := 1; i <= 20; i++ {
			jobs <- Job{ID: i, Name: fmt.Sprint("job", i)}
		}
		close(jobs)
	}()
	sum := 0
	for i := 0; i < 20; i++ {
		sum += <-results
	}
	fmt.Println("pool:", sum)
}

func release(ch chan Token) { fmt.Println("release handle, len", len(ch)) }

func tokens() {
	ch := make(chan Token, 3)
	ch <- Token{1}
	ch <- Token{2}
	t := <-ch
	fmt.Println("received", t.id)
	ch2 := clone(ch)
	ch <- Token{3}
	release(ch) // destroys one handle; the channel lives on through ch2
	fmt.Println("len via clone:", len(ch2))
	// ch2 is the last handle: tokens 2 and 3 are destroyed with it
}

func selectDrops() {
	full := make(chan Token) // unbuffered, no receiver: never ready
	ready := make(chan Token, 1)
	select {
	case full <- Token{10}:
		fmt.Println("impossible")
	case ready <- Token{11}:
		fmt.Println("sent 11")
	}
	fmt.Println("after select")
	t := <-ready
	fmt.Println("got", t.id)
}

func goArgs() {
	var wg sync.WaitGroup
	done := make(chan bool)
	d := clone(done)
	go func(t Token) {
		fmt.Println("goroutine has", t.id)
		finish(t) // destroyed before main is signalled (deterministic output)
		d <- true
	}(Token{20})
	<-done
	wg.Wait()
}

func finish(t Token) {}

func refOps(ch ref[chan int]) int {
	ch <- 7
	return <-ch + len(ch)
}

func main() {
	pipeline()
	pool()
	tokens()
	selectDrops()
	goArgs()
	c := make(chan int, 1)
	fmt.Println("through ref:", refOps(&c))
	var nc chan int
	fmt.Println("nil chan:", nc == nil, len(nc), cap(nc))
	nc = make(chan int)
	fmt.Println(nc == nil)
}
