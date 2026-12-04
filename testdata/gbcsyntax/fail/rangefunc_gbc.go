//go:build gbc

package main

// Split from fail/rangefunc.go (M53 T6): the iteration variables an
// iterator allows and iter.Pull as a type. Go enforces these rules
// itself (go/types reports them first for Go input).

import (
	"fmt"
	"iter"
)

func one(yield func(int) bool) {}

func none(yield func() bool) {}

func vars() {
	for a, b := range one { // ERROR type "range over one permits only one iteration variable"
		fmt.Println(a, b)
	}
	for a := range none { // ERROR type "range over none permits no iteration variables"
		fmt.Println(a)
	}
}

func pullType(p iter.Pull[int]) {} // ERROR unsupported "iter.Pull is not supported"

func main() {}
