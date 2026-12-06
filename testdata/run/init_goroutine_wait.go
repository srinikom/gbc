package main

// An init that waits for a goroutine it started
// (docs/design/0059-package-init-order.md decision 2): the goroutine is
// held until main starts, so the wait can never end; the deadlock
// detector stops the program and names the rule. Go runs this program
// (it prints "init got 42" and "main"); GBC diverges here on purpose.

// exit: 2
// stderr: package initialization is waiting for a goroutine started during initialization

import "fmt"

func init() {
	ch := make(chan int)
	go func() { ch <- 42 }()
	fmt.Println("init got", <-ch)
}

func main() {
	fmt.Println("main")
}
