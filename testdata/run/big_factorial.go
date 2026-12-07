// gocompat

// math/big (M73): 100! and Fibonacci numbers with *big.Int, the classic
// accumulators (z.Mul(z, x) passes a copy of z, 0070 decision 1), a
// *big.Int returned from a function and kept in a slice.
package main

import (
	"fmt"
	"math/big"
)

func factorial(n int64) *big.Int {
	f := big.NewInt(1)
	for i := int64(2); i <= n; i++ {
		f.Mul(f, big.NewInt(i))
	}
	return f
}

func fib(n int) *big.Int {
	a, b := big.NewInt(0), big.NewInt(1)
	for i := 0; i < n; i++ {
		a.Add(a, b)
		a, b = b, a
	}
	return a
}

func main() {
	fmt.Println(factorial(100))
	fmt.Println(factorial(25).String(), len(factorial(1000).String()))
	var fibs []*big.Int
	for _, n := range []int{10, 100, 300} {
		fibs = append(fibs, fib(n))
	}
	fmt.Println(fibs[0], fibs[1], fibs[2])
	sum := new(big.Int)
	for _, f := range fibs {
		sum.Add(sum, f)
	}
	fmt.Println(sum, sum.BitLen(), sum.ProbablyPrime(10))
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(factorial(30), fib(40), r)
	fmt.Println(q, r)
}
