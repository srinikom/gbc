//go:build gbc

package main

// Hand-written GBC: goroutines started during package initialization
// are held until main starts (docs/design/0059-package-init-order.md
// decision 1). An initializer starts a goroutine through an interface
// (0013's dependency order does not follow it) that reads b, declared
// after a; before M90 it raced with b's initializer under
// ThreadSanitizer. The Go form is testdata/run/init_goroutine.go.

import "fmt"

type Runner interface{ Run() }

type R struct{}

func (r ref[R]) Run() {
	n := 0
	for i := range b {
		n += len(b[i])
	}
	results <- n
}

var results = make(chan int, 1)

func start(r Runner) int {
	go func() { r.Run() }()
	return 1
}

var a = start(R{})

var b = build()

func build() []string {
	return []string{"x", "yy", "zzz"}
}

func main() {
	fmt.Println("main starts", a)
	fmt.Println(<-results)
}

// Equivalent Go program (Go starts the goroutine at once; it may read b
// before b's initializer ran, a data race in Go):
//
//	func (R) Run() {
//		n := 0
//		for _, s := range b {
//			n += len(s)
//		}
//		results <- n
//	}
//
// with the rest unchanged.
