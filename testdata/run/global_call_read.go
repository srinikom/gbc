// gocompat
// An init that fills several package-level variables still becomes
// their combined initializer (docs/design/0043, 0055) when functions
// read one of them through an index and call a method on the element
// (docs/design/0063-translator-corpus-gaps-2.md decision 5: such a
// call reads the variable it is read from, it does not write it).
package main

import (
	"fmt"
	"strings"
)

type op struct {
	name string
	prec int
}

func (o op) String() string { return fmt.Sprintf("%s/%d", o.name, o.prec) }

func (o op) apply(a, b int) int {
	switch o.name {
	case "+":
		return a + b
	case "*":
		return a * b
	}
	return 0
}

var (
	ops    []op
	byName map[string]int
	names  string
)

func init() {
	ops = []op{{"+", 1}, {"*", 2}}
	byName = map[string]int{}
	for i, o := range ops {
		byName[o.name] = i
	}
	var ns []string
	for _, o := range ops {
		ns = append(ns, o.name)
	}
	names = strings.Join(ns, " ")
}

func eval(name string, a, b int) int {
	i, ok := byName[name]
	if !ok {
		return -1
	}
	return ops[i].apply(a, b)
}

func main() {
	fmt.Println(eval("+", 2, 3), eval("*", 2, 3), eval("-", 2, 3))
	fmt.Println(ops[1].String(), names, len(byName))
}
