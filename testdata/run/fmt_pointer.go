// gocompat
// %p, %E and %G (M41 T11, docs/design/0037-utility-packages.md decision
// 5). Addresses differ from run to run, so the program prints their
// shape: 0x-prefixed hexadecimal (none with %#p), equal for the same
// pointer and different for two, "0x0" for a nil slice and map, widths applied as Go does.
package main

import (
	"fmt"
	"strings"
)

type point struct{ x, y int }

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

func shape(s string) string {
	if h, ok := strings.CutPrefix(s, "0x"); ok && isHex(h) {
		return "0x<hex>"
	}
	if isHex(s) {
		return "<hex>"
	}
	return "?" + s
}

func main() {
	p := &point{1, 2}
	r := &point{3, 4}
	xs := []int{1, 2, 3}
	m := map[string]int{"a": 1}
	ch := make(chan int)
	fmt.Println(shape(fmt.Sprintf("%p", p)), fmt.Sprintf("%p", p) == fmt.Sprintf("%p", p), fmt.Sprintf("%p", p) == fmt.Sprintf("%p", r))
	fmt.Println(shape(fmt.Sprintf("%#p", p)), shape(fmt.Sprintf("%p", xs)), shape(fmt.Sprintf("%p", m)), shape(fmt.Sprintf("%p", ch)))
	var nilSlice []int
	var nilMap map[string]int
	fmt.Printf("%p %p\n", nilSlice, nilMap)
	fmt.Printf("[%5p] [%-5p]\n", nilSlice, nilSlice)
	fmt.Println(len(fmt.Sprintf("%20p", p)))

	for _, f := range []float64{123400000.0, 1.5, -0.000012345, 0, 1e21, 1e-7} {
		fmt.Printf("%E|%e|%G|%g|%.3E|%.3G|%10.2E|%-12G|%+E|%#G\n", f, f, f, f, f, f, f, f, f, f)
	}
}
