// Borrowed temporaries that still have no place (0043 decision 1): a
// switch case expression (evaluated only when the earlier cases do not
// match) and a for loop's post statement.
package main

import (
	"fmt"
	"strings"
)

func has(s string) bool { return strings.Contains(s, "x") }

func pick(s string) int {
	switch {
	case len(s) == 0:
		return 0
	case has(s[1:]): // CANNOT "s[1:] must be borrowed but is not addressable here"
		return 1
	}
	return 2
}

func main() {
	n := 0
	for i := 0; i < 3; i, n = i+1, n+len(strings.TrimSpace(fmt.Sprint(i))) { // CANNOT "fmt.Sprint(i) must be borrowed but is not addressable here"
	}
	fmt.Println(pick(""), pick("ax"), n)
}
