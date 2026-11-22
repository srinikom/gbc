package main

// A goroutine blocked opening and then reading a named pipe (FIFO) does
// not stop the others (docs/design/0036-files-processes.md decision 4):
// with GBC_MAXPROCS=1 its worker gives up the processor for both calls.
// Meanwhile main reads a regular file repeatedly (the direct path, no
// handoff). The test writes the FIFO only after it has seen "main done".

import (
	"fmt"
	"io"
	"os"
	"runtime"
)

func reader(path string, ready chan<- bool, out chan<- int) {
	ready <- true
	f, err := os.Open(&path) // blocks until the test opens the FIFO for writing
	if err != nil {
		panic(err)
	}
	data, err := io.ReadAll(&*f)
	if err != nil {
		panic(err)
	}
	out <- len(data)
}

func ponger(in <-chan int, out chan<- int) {
	for v := range in {
		out <- v + 1
	}
}

func main() {
	got := make(chan int)
	ready := make(chan bool)
	go reader(clone(os.Args[1]), clone(ready), clone(got))
	<-ready // the reader is running: it reaches Open while main works
	runtime.Gosched()
	in := make(chan int)
	out := make(chan int)
	go ponger(clone(in), clone(out))
	self, _ := os.Executable()
	total := 0
	v := 0
	for i := 0; i < 1000; i++ {
		in <- v
		v = <-out
		if i%100 == 0 {
			f, err := os.Open(&self)
			if err != nil {
				panic(err)
			}
			var buf [4096]byte
			n, _ := f.Read(mut(buf[:]))
			total += n
			f.Close()
		}
	}
	msg := fmt.Sprint("main done ", v, " ", total > 0, "\n")
	os.Stdout.WriteString(&msg)
	fmt.Println("fifo:", <-got)
}
