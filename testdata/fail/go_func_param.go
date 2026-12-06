// A function parameter captured by a goroutine's literal moves into the
// goroutine (docs/design/0066-translator-corpus-gaps-3.md decision 7):
// calling it again after the go statement uses a moved value.
package main

import "fmt"

func twice(f func() int, done chan bool) {
	go func() {
		fmt.Println(f())
		done <- true
	}()
	fmt.Println(f()) // ERROR move "f is used after it was moved"
}

func main() {
	done := make(chan bool)
	twice(func() int { return 1 }, done)
	<-done
}
