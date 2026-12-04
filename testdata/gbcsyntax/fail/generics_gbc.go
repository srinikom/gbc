//go:build gbc

package main

// Split from fail/generics.go (M53 T6). In Go input, a type parameter
// whose values are zero-initialized or reassigned through a pointer gets
// the constraint copyable inferred (any -> copyable), and no directive
// keeps it any there, so these errors in generic code are not reached; a
// returned &x of a parameter makes it a box.

type Box[T any] struct{ v T }

func Zero[T any]() T {
	var z T
	return z // ERROR init "type parameter T may stand for a type with a destructor"
}

func Hold[T any](x T) ref[T] {
	return &x // ERROR lifetime "cannot return a reference to x"
}

func Alias[T any](x mut[T]) {
	r := &*x
	*x = *x // ERROR move "type parameter T may stand for a type with a destructor, which can be neither taken nor cloned" // ERROR borrow "cannot assign to *x because it is borrowed" // ERROR borrow "cannot move out of *x because it is borrowed"
	_ = r
}

func main() {}
