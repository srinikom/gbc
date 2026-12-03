// Translator warnings for Go input (maintenance fix, 2026-12-03): with
// -clone, the copy of a is reported at line 10 by gbc check/build/run
// (TestTranslateWarnings), also when the lowering cache is warm.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
