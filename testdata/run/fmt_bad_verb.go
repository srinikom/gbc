// gocompat
// A run-time Printf format whose verb is not one of fmt's: a multi-byte
// verb prints whole and a byte of invalid UTF-8 as U+FFFD in %!verb(...),
// and the argument keeps the verb's flags (M42 T8: found by FuzzTemplate).
package main

import "fmt"

func main() {
	for _, f := range []string{"%\x82", "a%\xffb", "%\xe2\x82", "%é", "%5\x82|", "%-4z|", "%日本"} {
		fmt.Printf("%q\n", fmt.Sprintf(f))
		fmt.Printf("%q\n", fmt.Sprintf(f, 1))
		fmt.Printf("%q\n", fmt.Sprintf(f, "s", 2))
	}
}
