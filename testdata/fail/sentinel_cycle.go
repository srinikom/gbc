package main

// A re-export cycle (0043 decision 8) is an initialization cycle.

import "fmt"

var ErrA = ErrB // ERROR type "initialization cycle"

var ErrB = ErrA

func main() {
	fmt.Println(ErrA, ErrB)
}
