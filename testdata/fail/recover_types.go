package main

// recover is only allowed directly in a deferred function literal of a
// function whose results have zero values (docs/design/0009-panics.md).

import "fmt"

type G struct{ n int }

func (g mut[G]) Drop() {}

func notDeferred() {
	r := recover() // ERROR unsupported "recover must be called directly in a function literal deferred"
	fmt.Println(r)
}

func nestedLiteral() {
	defer func() {
		f := func() { recover() } // ERROR unsupported "recover must be called directly"
		f()
	}()
}

func plainLiteral() {
	f := func() { recover() } // ERROR unsupported "recover must be called directly"
	defer f()                 // ERROR unsupported "defer of a function value is not supported"
}

func helper() { recover() } // ERROR unsupported "recover must be called directly"

func refResult(x ref[int]) ref[int] {
	defer func() { recover() }() // ERROR type "cannot recover in refResult: its result type ref[int] has no zero value"
	return x
}

func dropResult() G {
	defer func() { recover() }() // ERROR type "its result type G has no zero value"
	return G{1}
}

func args() {
	defer func() { recover(1) }() // ERROR type "wrong number of arguments to recover"
}

func panicStruct() {
	panic(G{1}) // ERROR unsupported "panic argument must be a string, number, bool or interface value"
}

func main() {}
