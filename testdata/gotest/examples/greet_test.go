package greet

import "fmt"

func ExampleHello() {
	fmt.Println(Hello("gopher"))
	// Output: Hello, gopher!
}

// The output is compared with spaces around it trimmed.
func ExampleHello_spaces() {
	fmt.Println("  ", Hello("a"))
	fmt.Println()
	// Output:
	// Hello, a!
}

func ExamplePrintAll() {
	PrintAll(map[string]bool{"x": true, "y": true, "z": true})
	// Unordered output:
	// Hello, z!
	// Hello, x!
	// Hello, y!
}

// Without an output comment an example is compiled, not run.
func ExampleHello_notRun() {
	panic("not run")
}

// An empty output comment expects no output.
func ExampleHello_silent() {
	_ = Hello("quiet")
	// Output:
}

func ExampleHello_wrong() {
	fmt.Println(Hello("world"))
	fmt.Println("extra line")
	// Output:
	// Hello, World!
}

// A failing unordered example prints its output as written: one line
// here, so that the report does not depend on map order.
func ExamplePrintAll_wrong() {
	PrintAll(map[string]bool{"b": true})
	// Unordered output:
	// Hello, a!
	// Hello, c!
}
