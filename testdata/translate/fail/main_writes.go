// Writes of package-level variables in main stay rejected, before its
// first go statement as after it (docs/design/0055-set-once-globals.md
// decision 6: a set-once cell is deferred).
package main

import "fmt"

var config []string

var late map[string]int

func worker(done chan bool) {
	fmt.Println(len(config), len(late))
	done <- true
}

func main() {
	config = []string{"a", "b"} // CANNOT "package-level variable config is modified after initialization"
	done := make(chan bool)
	go worker(done)
	late = map[string]int{"x": 1} // CANNOT "package-level variable late is modified after initialization"
	<-done
}
