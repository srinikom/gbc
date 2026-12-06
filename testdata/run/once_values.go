// gocompat
// sync.OnceValue, sync.OnceValues and sync.OnceFunc at package level
// (docs/design/0055-set-once-globals.md decision 3): the function runs
// once, during package initialization, and every call reads its value.
package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// OnceValue of a map, with a literal
var keywords = sync.OnceValue(func() map[string]int {
	m := map[string]int{}
	for i, k := range strings.Fields("break case chan const") {
		m[k] = i
	}
	return m
})

func isKeyword(s string) bool {
	_, ok := keywords()[s]
	return ok
}

// OnceValue of a slice, with a package function
func buildSquares() []int {
	var sq []int
	for i := 1; i <= 5; i++ {
		sq = append(sq, i*i)
	}
	return sq
}

var squares = sync.OnceValue(buildSquares)

// OnceValues: a value and whether it parsed
var parsed = sync.OnceValues(func() (int, bool) {
	n, err := strconv.Atoi("42")
	if err != nil {
		return 0, false
	}
	return n, true
})

// OnceFunc writing a variable read after its call
var digits []string

var loadDigits = sync.OnceFunc(func() {
	for i := 0; i < 3; i++ {
		digits = append(digits, strconv.Itoa(i))
	}
})

func digit(i int) string {
	loadDigits()
	return digits[i]
}

func main() {
	fmt.Println(isKeyword("chan"), isKeyword("func"), len(keywords()))
	fmt.Println(squares()[2], len(squares()))
	n, ok := parsed()
	fmt.Println(n, ok)
	fmt.Println(digit(0), digit(2))
	ch := make(chan string)
	for i := 0; i < 3; i++ {
		go func() {
			ch <- fmt.Sprint(isKeyword("case"), digit(1), squares()[0])
		}()
	}
	for i := 0; i < 3; i++ {
		fmt.Println(<-ch)
	}
}
