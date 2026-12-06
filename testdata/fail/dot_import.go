// Blank imports are accepted (docs/design/0066-translator-corpus-gaps-3.md
// decision 4); dot imports stay rejected.
package main

import (
	_ "crypto/md5"
	"fmt"
	. "strings" // ERROR unsupported "dot import is not supported by GBC"
)

func main() {
	fmt.Println(ToUpper("x")) // ERROR type "undefined: ToUpper"
}
