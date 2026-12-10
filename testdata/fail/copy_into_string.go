package main

// copy copies a string's bytes into a byte slice (docs/design/0072-
// translator-corpus-gaps-4.md decision 7m); a string destination stays
// go/types' error.

import "fmt"

func main() {
	s := "abc"
	n := copy(s, []byte("xyz")) // ERROR type "copy"
	fmt.Println(n, s)
}
