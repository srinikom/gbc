// Package greet is the M52 T5 fixture: example functions whose output
// gbc test checks as go test does (TestGbcTestExamples).
package greet

import "fmt"

// Hello greets name.
func Hello(name string) string { return "Hello, " + name + "!" }

// PrintAll prints each name's greeting, in the order of a map (so in
// any order).
func PrintAll(names map[string]bool) {
	for n := range names {
		fmt.Println(Hello(n))
	}
}
