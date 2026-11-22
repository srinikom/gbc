package main

// errors.AsType and clear (docs/design/0033-go-language-gaps.md decisions
// 4-5). AsType is errors.As under Go 1.26's name: in an if statement and
// in a comma-ok assignment, through a wrapping error. clear destroys every
// entry of a map (which stays non-nil and usable) or every element of a
// slice or view (which become zero values); clear of a nil map does
// nothing. Built with the leak check.

import (
	"errors"
	"fmt"
)

type argError struct {
	arg     int
	message string
}

func (e ref[argError]) Error() string { return fmt.Sprintf("%d - %s", e.arg, e.message) }

func f(arg int) (int, error) {
	if arg == 42 {
		return -1, &argError{arg, "can't work with it"}
	}
	return arg + 3, nil
}

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

func main() {
	_, err := f(42)
	if ae, ok := errors.AsType[argError](&err); ok {
		fmt.Println(ae.arg, ae.message)
	} else {
		fmt.Println("no match")
	}
	wrapped := fmt.Errorf("context: %w", err)
	ae, ok := errors.AsType[argError](&wrapped)
	fmt.Println(ok, ae.arg)
	_, err2 := f(1)
	_, ok2 := errors.AsType[argError](&err2)
	fmt.Println(ok2)

	m := map[string]*Res{"a": &Res{"a"}, "b": &Res{"b"}}
	clear(mut(m))
	fmt.Println(len(m), m == nil)
	m["c"] = &Res{"c"}
	fmt.Println(len(m))
	var nm map[string]int
	clear(mut(nm))
	fmt.Println(nm == nil)
	s := []*Res{&Res{"x"}, nil, &Res{"y"}}
	clear(mut(s[1:]))
	fmt.Println(len(s), s[0].name, s[2] == nil)
	words := []string{"p", "q"}
	clear(mut(words))
	fmt.Printf("%q\n", words)
	nums := map[int][]int{1: {1}, 2: {2, 2}}
	clear(mut(nums))
	fmt.Println(nums)
	fmt.Println("end")
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"errors"
//		"fmt"
//	)
//
//	type argError struct {
//		arg     int
//		message string
//	}
//
//	func (e *argError) Error() string { return fmt.Sprintf("%d - %s", e.arg, e.message) }
//
//	func f(arg int) (int, error) {
//		if arg == 42 {
//			return -1, &argError{arg, "can't work with it"}
//		}
//		return arg + 3, nil
//	}
//
//	type Res struct{ name string }
//
//	func main() {
//		_, err := f(42)
//		if ae, ok := errors.AsType[*argError](err); ok {
//			fmt.Println(ae.arg, ae.message)
//		} else {
//			fmt.Println("no match")
//		}
//		wrapped := fmt.Errorf("context: %w", err)
//		ae, ok := errors.AsType[*argError](wrapped)
//		fmt.Println(ok, ae.arg)
//		_, err2 := f(1)
//		_, ok2 := errors.AsType[*argError](err2)
//		fmt.Println(ok2)
//
//		m := map[string]*Res{"a": &Res{"a"}, "b": &Res{"b"}}
//		fmt.Println("drop a")
//		fmt.Println("drop b")
//		clear(m)
//		fmt.Println(len(m), m == nil)
//		m["c"] = &Res{"c"}
//		fmt.Println(len(m))
//		var nm map[string]int
//		clear(nm)
//		fmt.Println(nm == nil)
//		s := []*Res{&Res{"x"}, nil, &Res{"y"}}
//		fmt.Println("drop y")
//		clear(s[1:])
//		fmt.Println(len(s), s[0].name, s[2] == nil)
//		words := []string{"p", "q"}
//		clear(words)
//		fmt.Printf("%q\n", words)
//		nums := map[int][]int{1: {1}, 2: {2, 2}}
//		clear(nums)
//		fmt.Println(nums)
//		fmt.Println("end")
//		fmt.Println("drop x")
//		fmt.Println("drop c")
//	}
