// gocompat
package main

import "fmt"

// Variadic functions, spreads and fmt wrappers that are also valid Go
// (M17, docs/design/0019-variadics.md).

func sum(xs ...int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func maxOf(first int, rest ...int) int {
	m := first
	for _, x := range rest {
		if x > m {
			m = x
		}
	}
	return m
}

func logf(format string, args ...any) {
	fmt.Printf("log: "+format+"\n", args...)
}

func describe(args ...any) string {
	return fmt.Sprint(len(args), ": ", fmt.Sprintln(args...))
}

type Point struct{ X, Y int }

func (p Point) Scale(fs ...int) Point {
	for _, f := range fs {
		p.X *= f
		p.Y *= f
	}
	return p
}

func apply(f func(...int) int, xs []int) int { return f(xs...) }

func main() {
	fmt.Println(sum(), sum(1), sum(1, 2, 3))
	xs := []int{4, 5, 6}
	fmt.Println(sum(xs...), sum(xs[1:]...), len(xs))
	fmt.Println(maxOf(3), maxOf(3, 9, 2), maxOf(1, xs...))
	logf("%d items, %s, %v, %5.2f|%-4d|%x", 3, "ok", true, 3.14159, 7, 255)
	logf("missing %d %d", 1)
	logf("extra %d", 1, "two", 3.5)
	logf("plain")
	fmt.Print(describe("a", 1, 2.5, "b", nil, false))
	vals := []any{1, "two", 3.0, 'x'}
	fmt.Println(vals...)
	fmt.Print(vals...)
	fmt.Println()
	fmt.Printf("%v|%v|%v|%c\n", vals...)
	s := fmt.Sprintf("%03d-%s", 7, "x")
	fmt.Println(s)
	p := Point{1, 2}
	fmt.Println(p.Scale(), p.Scale(2), p.Scale(2, 3))
	fmt.Println(apply(sum, xs))
	var e any = 42
	if n, ok := e.(int); ok {
		fmt.Println("int", n)
	}
	switch v := e.(type) {
	case string:
		fmt.Println("string", v)
	case int:
		fmt.Println("int", v, "(switch)")
	}
	err := fmt.Errorf("%s failed after %d tries", "dial", 3)
	fmt.Println(err)
}
