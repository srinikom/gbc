// gocompat
// log (docs/design/0037-utility-packages.md, M41 T9); verified against
// Go by TestStdDifferentialLog. A Logger borrows its writer: one writes
// to os.Stdout, one to a bytes.Buffer that is read while the logger
// still holds it. Goroutines log through the standard logger (a mutex
// global, to standard error) while main changes its prefix (make tsan).
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"sync"
)

func main() {
	out := log.New(os.Stdout, "out: ", log.Lshortfile)
	out.Println("hello", 42)
	out.SetFlags(log.Lmsgprefix)
	out.Printf("%d items", 3)

	var buf bytes.Buffer
	bl := log.New(&buf, "[buf] ", 0)
	bl.Println("first")
	bl.Print("second")
	fmt.Print("buffer: ", buf.String())
	bl.SetPrefix("")
	bl.Print("third")
	fmt.Println(buf.Len(), bl.Prefix() == "", bl.Flags())

	log.SetFlags(0)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				log.Println("worker", i, j)
			}
		}()
	}
	for j := 0; j < 50; j++ {
		log.SetPrefix(fmt.Sprintf("p%d ", j%3))
	}
	wg.Wait()
	fmt.Println(log.Prefix(), log.Flags())
}
