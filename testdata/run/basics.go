// gocompat
package main

import "fmt"

const (
	A = iota
	B
	C
)

const Big = 1 << 40

type Celsius float64

func fib(n int) int {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func main() {
	fmt.Println(A, B, C, Big)
	fmt.Println(fib(20), gcd(84, 36))
	var i8 int8 = 127
	i8++
	fmt.Println(i8)
	var u8 uint8 = 0
	u8--
	fmt.Println(u8)
	var u uint32 = 1
	fmt.Println(u<<31, u<<32, -7/2, -7%2, 7/-2)
	x := 1
	fmt.Println(x<<62, x<<63, x<<64, -8>>1, -1>>70)
	fmt.Println(0x1F&^0x3, 6|9, 6^3, ^5)
	var f float64 = 10
	fmt.Println(f/4, f*0.1, int(f/3), float64(7)/2)
	t := Celsius(36.6)
	fmt.Println(t, float64(t)+1)
	fmt.Println(min(3, 1, 2), max(2.5, 1.0))
	b := true && !false || false
	fmt.Println(b, 3 < 4, "abc" < "abd")
	var r rune = 'A' + 2
	fmt.Println(r, string(r))
	fmt.Println(1e6, 1e-7, 123456789.0, 0.000123, 100.0)
}
