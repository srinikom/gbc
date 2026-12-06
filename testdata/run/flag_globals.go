// gocompat
// Package-level variables bound by flag.XxxVar (docs/design/
// 0055-set-once-globals.md decision 5) become flag handles: the flag
// set writes them when it parses or sets them, the program reads them anywhere,
// goroutines included.
package main

import (
	"flag"
	"fmt"
)

var (
	verbose = false
	name    string
	count   = 3
)

var level int

func init() {
	flag.IntVar(&level, "level", 2, "the level")
}

func describe() string {
	if verbose {
		return fmt.Sprintf("%s x%d (level %d, verbose)", name, count, level)
	}
	return fmt.Sprintf("%s x%d (level %d)", name, count, level)
}

func main() {
	flag.BoolVar(&verbose, "v", verbose, "verbose output")
	flag.StringVar(&name, "name", "gbc", "a name")
	flag.IntVar(&count, "n", count, "a count")
	fmt.Println(describe())
	flag.Parse()
	for _, kv := range [][2]string{{"v", "true"}, {"name", "flags"}, {"n", "5"}, {"level", "7"}} {
		if err := flag.Set(kv[0], kv[1]); err != nil {
			fmt.Println(err)
		}
	}
	fmt.Println(describe())
	done := make(chan string)
	for i := 0; i < 3; i++ {
		go func() { done <- describe() }()
	}
	for i := 0; i < 3; i++ {
		fmt.Println(<-done)
	}
}
