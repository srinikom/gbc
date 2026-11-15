package main

import (
	"errors"
	"fmt"
	"strconv"
)

// Named results (M18, docs/design/0020-named-results.md): zero-initialized
// variables of the body, bare returns, deferred calls that change the
// results after return, and recover setting them.

type T struct{ name string }

func (t mut[T]) Drop() { fmt.Println("drop", t.name) }

func divmod(a, b int) (q, r int) {
	q = a / b
	r = a % b
	return
}

func parse(s ref[string]) (n int, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("parse %q: %v", *s, err)
		}
	}()
	n, err = strconv.Atoi(s)
	return
}

func safeDiv(a, b int) (res int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("division failed")
			res = -1
		}
	}()
	res = a / b
	return res, nil
}

func counter() (n int) {
	defer func() { n *= 2 }()
	n = 3
	return n + 1
}

func swap(a, b string) (x, y string) {
	return b, a
}

func names() (first, last string) {
	first = "ada"
	{
		last := "shadow"
		_ = last
	}
	last = "lovelace"
	return
}

// A named result with a destructor: replaced values are destroyed, the
// final one is returned (not destroyed here).
func make3() (t T) {
	t = T{"first"}
	t = T{"second"}
	if len(t.name) > 0 {
		return T{"third"}
	}
	return
}

func build() (out []string, n int) {
	for i := 0; i < 3; i++ {
		out = append(out, fmt.Sprint("item", i))
		n += i
	}
	return
}

func main() {
	q, r := divmod(17, 5)
	fmt.Println(q, r)
	n, err := parse(&"42")
	fmt.Println(n, err)
	n, err = parse(&"4x2")
	fmt.Println(n, err)
	n, err = safeDiv(7, 2)
	fmt.Println(n, err)
	n, err = safeDiv(7, 0)
	fmt.Println(n, err)
	fmt.Println(counter())
	x, y := swap("a", "b")
	fmt.Println(x, y)
	f, l := names()
	fmt.Println(f, l)
	t := make3()
	fmt.Println("got", t.name)
	items, total := build()
	fmt.Println(items, total)
}
