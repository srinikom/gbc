package main

// Files and goroutines (docs/design/0015-stdlib-io.md): os.File is Send
// and Sync — goroutines may share a borrowed file (Write takes a shared
// receiver; the OS serializes writes) and files move through channels.

import (
	"bufio"
	"fmt"
	"os"
	"sync"
)

func main() {
	name := "conc.txt"
	f, err := os.Create(&name)
	if err != nil {
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			fmt.Fprintf(&f, "goroutine %d\n", i)
		})
	}
	wg.Wait()
	ch := make(chan *os.File, 1)
	ch <- f
	g := <-ch
	done := make(chan int)
	d := clone(done)
	go func() {
		h, _ := os.Open(&"conc.txt")
		sc := bufio.NewScanner(&h)
		n := 0
		for sc.Scan() {
			n++
		}
		d <- n
	}()
	fmt.Println("lines", <-done, g.Name())
	os.Remove(&name)
}
