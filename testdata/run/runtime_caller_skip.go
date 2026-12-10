// runtime.Caller(skip) with skip > 0 (docs/design/0072-translator-
// corpus-gaps-4.md decision 11, M94 T17): GBC records no call frames,
// so it reports no caller (ok == false), which Go allows; gbc build
// -explain lists the call. getopt's calledFrom then returns "". Go
// reports the caller; the equivalent Go program, whose output equals
// this fixture's, treats ok == true as GBC's ok == false (see the end).
package main

import (
	"fmt"
	"runtime"
	"strings"
)

func calledFrom() string {
	for i := 2; ; i++ {
		_, file, line, ok := runtime.Caller(i)
		if !ok {
			return ""
		}
		if !strings.HasSuffix(file, "_test.go") {
			return fmt.Sprintf("%s:%d", file, line)
		}
	}
}

func main() {
	pc, file, line, ok := runtime.Caller(1)
	fmt.Println(pc, file == "", line, ok)
	fmt.Printf("%q\n", calledFrom())
	fmt.Println(runtime.FuncForPC(pc) == nil)
}

// The equivalent Go program (go run prints the same):
//
//	package main
//
//	import "fmt"
//
//	func main() {
//		fmt.Println(0, true, 0, false)
//		fmt.Printf("%q\n", "")
//		fmt.Println(true)
//	}
