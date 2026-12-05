// An init function that alone writes several package-level variables
// becomes their one initializer (0043 decision 3): maps, a compiled
// pattern-like value, an int and a bool, with and without initializers,
// a bare return in the init.
package main

import (
	"fmt"
	"sort"
	"strings"
)

type matcher struct {
	prefix string
	parts  []string
}

func compile(p string) *matcher {
	return &matcher{prefix: p[:1], parts: strings.Split(p, "/")}
}

var ops map[string]int

var names = map[int]string{0: "zero"}

var versionRe *matcher

var limit int

var verbose bool

var unrelated = strings.Repeat("ab", 2)

func init() {
	ops = map[string]int{"=": 0, "<": 1, ">": 2}
	for k, v := range ops {
		names[v+1] = "op" + k
	}
	versionRe = compile("v/1/2")
	limit = len(ops) * 10
	if len(unrelated) == 0 {
		return
	}
	verbose = true
}

func main() {
	var keys []string
	for k := range ops {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println(keys, len(names), names[0], names[2])
	fmt.Println(versionRe.prefix, versionRe.parts, limit, verbose, unrelated)
}
