//go:build gbc

package main

// Named results (M18): scoping.

func shadow() (err error) {
	if true {
		err := error(nil)
		_ = err
		return // ERROR type "result parameter err not in scope at return"
	}
	return
}

func dup(x int) (x int) { // ERROR type "duplicate argument x"
	return 0
}

func main() {}
