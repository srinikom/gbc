package main

// An undefined method of a borrowed library value (GBC's regexp has no
// MatchReader) is reported as undefined, without the hint about Go
// pointers into a value's storage, which is about lifetimes
// (TestTranslateUndefinedNoHint).

import (
	"fmt"
	"regexp"
	"strings"
)

func match(re *regexp.Regexp, s string) bool {
	return re.MatchReader(strings.NewReader(s)) // CANNOT "has no field or method MatchReader"
}

func main() {
	re := regexp.MustCompile("a+")
	fmt.Println(match(re, "caat"))
}
