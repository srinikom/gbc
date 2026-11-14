package main

// A goroutine blocked in a read of standard input does not stop the
// others (docs/design/0017-scheduler.md): with GBC_MAXPROCS=1 its worker
// gives up the processor for the system call. The test writes stdin only
// after it has seen "main done".

import (
	"bufio"
	"fmt"
	"os"
)

func reader(out chan<- int) {
	sc := bufio.NewScanner(&os.Stdin)
	n := 0
	for sc.Scan() {
		n++
	}
	out <- n
}

func ponger(in <-chan int, out chan<- int) {
	for v := range in {
		out <- v + 1
	}
}

func main() {
	lines := make(chan int)
	go reader(clone(lines))
	in := make(chan int)
	out := make(chan int)
	go ponger(clone(in), clone(out))
	v := 0
	for i := 0; i < 1000; i++ {
		in <- v
		v = <-out
	}
	msg := fmt.Sprint("main done ", v, "\n")
	os.Stdout.WriteString(&msg)
	fmt.Println("lines:", <-lines)
}
