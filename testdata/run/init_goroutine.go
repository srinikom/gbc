package main

// Goroutines started during package initialization are held until main
// starts (docs/design/0059-package-init-order.md decision 1). An
// initializer starts a goroutine through an interface (0013's
// dependency order does not follow it) that reads b, initialized after
// a: before M90 the goroutine raced with b's initializer (M86 Blockers,
// reproduced under ThreadSanitizer). Not gocompat: Go starts the
// goroutine at once, so it may see b before its initializer ran (a data
// race in Go too: go run -race reports it); GBC always prints 3.

import (
	"fmt"
	"runtime"
)

type Runner interface{ Run() }

type R struct{}

func (R) Run() {
	n := 0
	for _, s := range b {
		n += len(s)
	}
	results <- n
}

var results = make(chan int, 2)

func start(r Runner) int {
	go func() { r.Run() }()
	return 1
}

var a = start(R{})

var b = build()

func build() []string {
	return []string{"x", "yy", "zzz"}
}

func init() {
	// a goroutine an init starts is held too, and counts as a goroutine
	go func() { results <- len(b) }()
	fmt.Println("init: goroutines", runtime.NumGoroutine())
}

func main() {
	fmt.Println("main starts", a)
	x, y := <-results, <-results
	if x > y {
		x, y = y, x
	}
	fmt.Println(x, y)
}
