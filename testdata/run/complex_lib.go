// gocompat

package main

// complex128 in library and language corners (docs/design/0053-complex-numbers.md):
// switch on complex values, reflect.Complex128, encoding/json rejecting
// complex values, slices of complex values, arrays, struct printing,
// channels and closures.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
)

type S struct {
	Z complex128
	N int
}

func main() {
	for _, c := range []complex128{1, 1i, 2 + 2i} {
		switch c {
		case 1:
			fmt.Println("one")
		case 1i, 2i:
			fmt.Println("i")
		default:
			fmt.Println("other", c)
		}
	}
	fmt.Println(reflect.TypeOf(1i).Kind(), reflect.TypeOf(1i).String(), reflect.TypeOf(1i).Kind() == reflect.Complex128)
	_, err := json.Marshal(S{Z: 1i})
	fmt.Println(err)
	xs := []complex128{1, 2i, 3}
	fmt.Println(slices.Contains(xs, 2i), slices.Index(xs, 3), slices.Equal(xs, xs))
	var arr [3]complex128
	arr[1] = 5i
	b := arr
	fmt.Println(b[1] == arr[1], b)
	s := S{Z: 2i}
	fmt.Printf("%v %+v %#v\n", s, s, s)
	ch := make(chan complex128, 1)
	ch <- 3i
	fmt.Println(<-ch)
	f := func(z complex128) complex128 { return z * z }
	fmt.Println(f(1i))
}
