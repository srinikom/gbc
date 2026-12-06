// gocompat
package main

// An init that fills package-level variables and starts goroutines
// becomes their initializer (docs/design/0059-package-init-order.md
// decision 3): the goroutines start when main starts (held until main),
// so the package functions they run may read the finished variables.

import (
	"fmt"
	"sort"
)

var results = make(chan string, 3)

var table map[string]int

func watch() {
	keys := []string{}
	for k := range table {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	results <- fmt.Sprint("watch ", keys, " ", table["b"])
}

func init() {
	table = map[string]int{"a": 1, "b": 2}
	table["c"] = 3
	go watch()
}

// several variables, a helper, and a goroutine started with an argument
var names []string
var sizes map[string]int

func add(n string) {
	names = append(names, n)
	sizes[n] = len(n)
}

func report(prefix string) {
	results <- fmt.Sprint(prefix, " ", names, " ", sizes["three"])
}

func init() {
	sizes = map[string]int{}
	add("one")
	add("three")
	go report("report")
}

func main() {
	got := []string{<-results, <-results}
	sort.Strings(got)
	for _, s := range got {
		fmt.Println(s)
	}
	fmt.Println(len(table), len(names))
}
