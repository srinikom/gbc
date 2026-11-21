// Function literals passed to library callbacks (M37): slices.SortFunc's
// cmp borrows its arguments in GBC, so the literal's parameters become
// ref[T], inline or through a local the literal defines, and direct calls
// of that local borrow their arguments too.
package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

type person struct {
	name string
	age  int
}

func main() {
	fruits := []string{"peach", "banana", "kiwi"}
	lenCmp := func(a, b string) int {
		return cmp.Compare(len(a), len(b))
	}
	slices.SortFunc(fruits, lenCmp)
	fmt.Println(fruits, lenCmp("ab", "c"))
	people := []person{{"Jax", 37}, {"TJ", 25}, {"Alex", 72}}
	slices.SortFunc(people, func(a, b person) int {
		return cmp.Compare(a.age, b.age)
	})
	fmt.Println(people)
	slices.SortFunc(people, func(a, b person) int {
		return strings.Compare(a.name, b.name)
	})
	fmt.Println(people[0].name, people[2].name)
}
