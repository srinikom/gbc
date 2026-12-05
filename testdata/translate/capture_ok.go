package main

// Escaping function literals whose captured Copy variables may be copied
// into the closure because no other code sees them change
// (maintenance, 2026-12-04; the rejected cases are in
// testdata/translate/fail/capture_copy.go): a generator keeping its own
// counter, a parameter changed before the literal is created, the
// per-iteration variables of range and three-clause loops.

import "fmt"

func gen() func() int {
	n := 0
	return func() int { n++; return n }
}

func adder(base int) func(int) int {
	base *= 2
	return func(x int) int { return base + x }
}

func main() {
	g := gen()
	g()
	fmt.Println(g())
	k := 10
	k++
	f := adder(k)
	fmt.Println(f(1), k)
	var fs []func() int
	for i := range 3 {
		fs = append(fs, func() int { return i * i })
	}
	for j := 0; j < 2; j++ {
		c := j
		fs = append(fs, func() int { c += 10; return c })
	}
	for i := range fs {
		fmt.Print(fs[i](), " ")
	}
	fmt.Println()
}
