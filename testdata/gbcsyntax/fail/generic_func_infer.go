//go:build gbc

package main

// Generic function values whose type arguments cannot be inferred from
// the target type (docs/design/0029-generic-function-values.md
// decision 2).

import "fmt"

func Show[T any](x ref[T]) string { return fmt.Sprint(*x) }

func Tag[T, U any](x ref[T]) string { return fmt.Sprint(*x) }

func Two[T any](a, b T) T { return a }

func Map[T, U any](xs view[T], f func(ref[T]) U) []U { return nil }

func Keep[T any](f func(T) T) {}

func main() {
	f := Show                            // ERROR type "cannot use generic function Show without instantiation"
	var h func(int) string = Show        // ERROR type "cannot use generic function Show as func(int) string value (Show's parameter is ref[T])"
	var t func(ref[int]) string = Tag    // ERROR type "cannot use generic function Tag as func(ref[int]) string value: cannot infer U"
	var w func(int) int = Two            // ERROR type "cannot use generic function Two as func(int) int value (Two has 2 parameters)"
	var r func(ref[int]) = Show          // ERROR type "cannot use generic function Show as func(ref[int]) value (Show has 1 results)"
	var s func(ref[int]) int = Show      // ERROR type "cannot use generic function Show as func(ref[int]) int value (Show's result is string)"
	xs := []int{1}
	_ = Map(xs[:], Tag)                  // ERROR type "in call to Map, cannot infer U"
	Keep(Two)                            // ERROR type "in call to Keep, cannot infer T"
	_, _, _, _, _, _ = f, h, t, w, r, s
}
