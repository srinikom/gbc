package main

// Library iterators (docs/design/0034-iterators.md decisions 2 and 6):
// slices.All/Values/Backward yield values for Copy elements and borrows
// otherwise; Collect and Sorted take the yielded values (cloning borrowed
// ones); maps.Keys yields copies of the keys and Values/All lend non-Copy
// values; strings.SplitSeq/FieldsSeq/Lines yield fresh strings. Elements
// with destructors stay owned by their slice.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

func main() {
	nums := []int{5, 2, 8, 1}
	for i, v := range slices.All(&nums) {
		fmt.Println(i, v*10)
	}
	for i, v := range slices.Backward(&nums) {
		if i < 2 {
			break
		}
		fmt.Println("back", i, v)
	}
	fmt.Println(slices.Sorted(slices.Values(&nums)), slices.Collect(slices.Values(&nums)))

	words := []string{"pear", "fig", "apple"}
	longest := ""
	for w := range slices.Values(&words) {
		if len(*w) > len(longest) {
			longest = clone(*w)
		}
	}
	fmt.Println(longest, slices.Sorted(slices.Values(&words)))

	rs := []Res{{name: "a"}, {name: "b"}}
	for i, r := range slices.All(&rs) {
		fmt.Println("res", i, r.name)
	}

	stock := map[string]int{"kiwi": 3, "plum": 7, "lime": 1}
	fmt.Println(slices.Sorted(maps.Keys(&stock)))
	fmt.Println(slices.Sorted(maps.Values(&stock)))
	total := 0
	for k, v := range maps.All(&stock) {
		total += len(k) * v
	}
	fmt.Println("total", total)
	byLen := map[int]string{}
	for _, w := range slices.All(&words) {
		byLen[len(*w)] = clone(*w)
	}
	copied := maps.Collect(maps.All(&byLen))
	for _, k := range slices.Sorted(maps.Keys(&copied)) {
		fmt.Println(k, copied[k])
	}

	csv := "a,b,,c"
	for f := range strings.SplitSeq(&csv, &",") {
		fmt.Printf("%q ", f)
	}
	fmt.Println()
	text := "  go   is\tfun "
	fmt.Println(slices.Collect(strings.FieldsSeq(&text)))
	poem := "roses\nviolets\n\nend"
	for l := range strings.Lines(&poem) {
		fmt.Printf("%q\n", l)
	}
	fmt.Println("end")
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"fmt"
//		"maps"
//		"slices"
//		"strings"
//	)
//
//	type Res struct{ name string }
//
//	func main() {
//		nums := []int{5, 2, 8, 1}
//		for i, v := range slices.All(nums) {
//			fmt.Println(i, v*10)
//		}
//		for i, v := range slices.Backward(nums) {
//			if i < 2 {
//				break
//			}
//			fmt.Println("back", i, v)
//		}
//		fmt.Println(slices.Sorted(slices.Values(nums)), slices.Collect(slices.Values(nums)))
//
//		words := []string{"pear", "fig", "apple"}
//		longest := ""
//		for w := range slices.Values(words) {
//			if len(w) > len(longest) {
//				longest = w
//			}
//		}
//		fmt.Println(longest, slices.Sorted(slices.Values(words)))
//
//		rs := []Res{{name: "a"}, {name: "b"}}
//		for i, r := range slices.All(rs) {
//			fmt.Println("res", i, r.name)
//		}
//
//		stock := map[string]int{"kiwi": 3, "plum": 7, "lime": 1}
//		fmt.Println(slices.Sorted(maps.Keys(stock)))
//		fmt.Println(slices.Sorted(maps.Values(stock)))
//		total := 0
//		for k, v := range maps.All(stock) {
//			total += len(k) * v
//		}
//		fmt.Println("total", total)
//		byLen := map[int]string{}
//		for _, w := range slices.All(words) {
//			byLen[len(w)] = w
//		}
//		copied := maps.Collect(maps.All(byLen))
//		for _, k := range slices.Sorted(maps.Keys(copied)) {
//			fmt.Println(k, copied[k])
//		}
//
//		csv := "a,b,,c"
//		for f := range strings.SplitSeq(csv, ",") {
//			fmt.Printf("%q ", f)
//		}
//		fmt.Println()
//		text := "  go   is\tfun "
//		fmt.Println(slices.Collect(strings.FieldsSeq(text)))
//		poem := "roses\nviolets\n\nend"
//		for l := range strings.Lines(poem) {
//			fmt.Printf("%q\n", l)
//		}
//		fmt.Println("end")
//		fmt.Println("drop a")
//		fmt.Println("drop b")
//	}
