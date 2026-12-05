// gocompat
// stack: 4194304
package main

// Goroutine stack size (docs/design/0017-scheduler.md): this recursion
// needs about 1 MiB of stack, more than the 256 KiB default; the program
// is built with -stack=4M (AddressSanitizer frames are larger).

import "fmt"

func depth(n int) int {
	var pad [128]int
	pad[n%128] = n
	if n == 0 {
		return pad[0]
	}
	return depth(n-1) + pad[n%128] - n + 1
}

func main() {
	done := make(chan int)
	go func(out chan<- int) { out <- depth(1000) }(done)
	fmt.Println("depth:", <-done)
}
