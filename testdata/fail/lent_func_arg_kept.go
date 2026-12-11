package main

// A local closure passed to a func(...) parameter of a defined function
// type borrows (docs/design/0072-translator-corpus-gaps-4.md decision
// 13); a function of that type that keeps the parameter takes an owning
// closure instead, so it cannot be converted to the type.

import "fmt"

type Hash func(files []string, open func(string) string) string

type keeper struct{ open func(string) string }

func Keep(files []string, open func(string) string) string {
	k := &keeper{open: open}
	return k.open(files[0])
}

func run(dir string, h Hash) string {
	op := func(name string) string { return dir + name }
	return h([]string{"a"}, op)
}

func main() {
	fmt.Println(run("d/", Keep)) // ERROR type "cannot use Keep (type func([]string, *func(string) string) string) as type func([]string, func(string) string) string"
}
