package main

// Integer and bool variables shared with escaping closures (M56,
// docs/design/0046-shared-captures.md decision 5): the uses an atomic
// handle cannot express are rejected, naming the variable.

import (
	"fmt"
	"iter"
	"strconv"
)

func addressTaken() {
	n := 0
	fs := []func(){func() { n++ }}
	fs[0]()
	p := &n // CANNOT "n is captured by a function literal that outlives its statement and changed while other code uses it; GBC shares it as arc[atomic.Int64], but its address is taken here"
	fmt.Println(*p)
}

func multiAssign() {
	var err error
	n := 0
	fs := []func(){func() { n++ }}
	fs[0]()
	n, err = strconv.Atoi("7") // CANNOT "it is assigned together with other values here: assign it in a statement of its own"
	fmt.Println(n, err)
}

func rangeVar() {
	k := 0
	fs := []func(){func() { k += 2 }}
	fs[0]()
	for k = range 3 { // CANNOT "it is a range clause's variable here"
	}
	fmt.Println(k)
}

func param(n int) []func() {
	fs := []func(){func() { n++ }} // CANNOT "only a local declared on its own (n := ... or var n T) can be shared"
	fmt.Println(n)
	return fs
}

func iterator() iter.Seq[int] {
	calls := 0
	defer func() { fmt.Println(calls) }()
	return func(yield func(int) bool) {
		calls++ // CANNOT "a returned iterator keeps copies of what it captures and cannot hold the handle"
		yield(calls)
	}
}

func pair() {
	a, b := 0, 1
	fs := []func(){func() { a += b }} // CANNOT "only a local declared on its own (a := ... or var a T) can be shared"
	fs[0]()
	fmt.Println(a)
}

func main() {
	addressTaken()
	multiAssign()
	rangeVar()
	param(1)
	for range iterator() {
	}
	pair()
}
