// gocompat
// Comma-ok type assertions on a borrowed interface
// (docs/design/0063-translator-corpus-gaps-2.md decision 3): the
// parameter a is a borrowed any in GBC, so an asserted value borrows
// a's dynamic value; Go code uses it as a value (arithmetic,
// conversions, comparisons, range, index, len) and passes it on.
package main

import (
	"fmt"
	"sort"
	"strings"
)

func double(a any) float64 {
	g, ok := a.(float64)
	if !ok {
		return 0
	}
	return g * 2
}

func toInt64(a any) int64 {
	n, ok := a.(int)
	if !ok || n < 0 {
		return -1
	}
	return int64(n)
}

func sum(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func keys(m map[string]int) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func total(a any) int {
	t := 0
	if xs, ok := a.([]int); ok {
		for _, x := range xs {
			t += x
		}
		t += sum(xs) + len(xs) + xs[0]
	}
	if m, ok := a.(map[string]int); ok {
		for _, v := range m {
			t += v
		}
		t += len(keys(m)) + m["a"]
	}
	return t
}

func describe(a any) string {
	s, ok := a.(string)
	if !ok {
		return "?"
	}
	switch s {
	case "time-local":
		return "local"
	}
	if s == "true" || strings.HasPrefix(s, "x") {
		return "yes:" + s
	}
	return strings.ToUpper(s)
}

func flag(a any) bool {
	b, ok := a.(bool)
	return ok && !b
}

func main() {
	fmt.Println(double(1.5), double("x"), toInt64(3), toInt64(-2), toInt64(2.5))
	fmt.Println(total([]int{1, 2, 3}), total(map[string]int{"a": 3, "b": 4}), total(7))
	fmt.Println(describe("time-local"), describe("true"), describe("xy"), describe("go"), describe(1))
	fmt.Println(flag(false), flag(true), flag(0))
}
