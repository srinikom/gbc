package greet_test

import (
	"fmt"
	"testing"

	"example.com/examples"
)

func TestHello(t *testing.T) {
	if greet.Hello("t") != "Hello, t!" {
		t.Error("Hello")
	}
}

func Example() {
	fmt.Println(greet.Hello("package"))
	// Output: Hello, package!
}
