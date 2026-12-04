//go:build gbc

package main

// The swap idiom needs two places of one type
// (docs/design/0030-generic-stdlib.md decision 1).

func main() {
	var s string
	var n int
	s, n = n, s // ERROR type "cannot use n (type int) as type string in assignment" // ERROR type "cannot use s (type string) as type int in assignment"
	_, _ = s, n
}
