// gocompat

package main

// defer + recover (docs/design/0009-panics.md): recovered runtime errors
// are error values with Go's messages, a recovering function returns the
// results its return statement set (zero values otherwise), deferred
// calls run LIFO while unwinding, and a panic raised by a deferred call
// replaces the current one.

import (
	"errors"
	"fmt"
)

func div(a, b int) int { return a / b }

// safeDiv recovers; it then returns the zero value (named results, with
// which Go code would report the failure, are not supported).
func safeDiv(a, b int) int {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("  recovered:", r)
		}
	}()
	return div(a, b)
}

func index(xs []int, i int) string {
	defer func() {
		r := recover()
		if e, ok := r.(error); ok {
			fmt.Println("  error:", e.Error())
		}
	}()
	label := fmt.Sprint("element ", i)
	return label + fmt.Sprint(" = ", xs[i])
}

func order() {
	defer fmt.Println("  deferred 1")
	defer func() {
		fmt.Println("  deferred 2 recovers:", recover())
	}()
	defer fmt.Println("  deferred 3")
	panic("order")
}

func replaced() {
	defer func() {
		fmt.Println("  outer sees:", recover())
	}()
	defer func() {
		panic("second")
	}()
	panic("first")
}

func returnSet() int {
	defer func() {
		fmt.Println("  recovered:", recover())
	}()
	defer func() {
		panic("panic in a deferred call after return")
	}()
	return 7
}

func values() {
	defer func() { fmt.Println("  int:", recover()) }()
	panic(42)
}

func errValue() {
	defer func() {
		r := recover()
		err, ok := r.(error)
		fmt.Println("  is error:", ok, err.Error())
	}()
	panic(errors.New("custom failure"))
}

func noPanic() {
	defer func() {
		fmt.Println("  recover without a panic:", recover())
	}()
	fmt.Println("  body runs normally")
}

func nested(depth int) int {
	if depth == 0 {
		var m map[string]int
		m["x"] = 1
	}
	return nested(depth-1) + 1
}

func catchNested() int {
	defer func() {
		fmt.Println("  caught from depth:", recover())
	}()
	return nested(3)
}

func main() {
	fmt.Println("safeDiv(7, 2) =", safeDiv(7, 2))
	fmt.Println("safeDiv(1, 0) =", safeDiv(1, 0))
	fmt.Printf("index: %q\n", index([]int{1, 2, 3}, 1))
	fmt.Printf("index: %q\n", index([]int{1, 2, 3}, 5))
	fmt.Println("order:")
	order()
	fmt.Println("replaced:")
	replaced()
	fmt.Println("returnSet:", returnSet())
	values()
	errValue()
	noPanic()
	fmt.Println("catchNested:", catchNested())
}
