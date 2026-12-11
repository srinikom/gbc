// gocompat
// A func(x any) whose type switch writes through a case binding of a
// pointer or interface type takes x as mut[any] (maintenance
// 2026-12-10): field writes through case *C, a mutating method through
// case Counter, both in one switch; a value case only read.
package main

import "fmt"

type C struct{ n int }

func (c *C) Inc() { c.n++ }

type Counter interface{ Inc() }

type K struct {
	n    int
	name string
}

func (k *K) Inc() { k.n++ }

type V struct{ n int }

func bump(x any) {
	switch v := x.(type) {
	case *C:
		v.n += 10
	case Counter:
		v.Inc()
	}
}

func rename(x any, name string) {
	switch v := x.(type) {
	case *K:
		fmt.Println("before", v.name)
		v.name = name
		v.Inc()
	}
}

func readCase(x any) int {
	switch v := x.(type) {
	case V:
		return v.n
	}
	return -1
}

func describe(x any) string {
	switch v := x.(type) {
	case *C:
		return fmt.Sprint("C ", v.n)
	case *K:
		return fmt.Sprint("K ", v.n, " ", v.name)
	}
	return "?"
}

func main() {
	c := &C{1}
	bump(c)
	k := &K{n: 5, name: "k"}
	bump(k)
	rename(k, "renamed")
	fmt.Println(describe(c), describe(k))
	v := V{1}
	fmt.Println(readCase(v), v.n)
	xs := []any{&C{2}, &K{n: 3}}
	for _, x := range xs {
		bump(x)
	}
	fmt.Println(describe(xs[0]), describe(xs[1]))
}
