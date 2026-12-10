// gocompat
// args: -v -q extra
// exit: 2
// stderr: flag provided but not defined: -q

// flag.Usage and FlagSet.Usage replaced by named functions and
// capture-free literals and called by Parse on an unknown flag;
// io.LimitReader read to the end with limits below and above the
// input; a multi-value call returned into an io.ReadCloser result
// (docs/design/0072-translator-corpus-gaps-4.md decision 7a, 7b, 7k).
// Go exits with status 2 and the same stderr line; Usage's own line
// goes to stdout so the comparison with go run sees it.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

var verbose = flag.Bool("v", false, "verbose output")

func usage() {
	fmt.Fprintf(os.Stderr, "usage: flag_usage [-v] file...\n")
	flag.PrintDefaults()
	fmt.Println("usage called, verbose =", *verbose)
}

func setUsage() {
	fmt.Println("set usage")
}

func open(name string) (io.ReadCloser, error) {
	return os.Open(name)
}

func readLimited(s string, n int64) {
	r := strings.NewReader(s)
	data, err := io.ReadAll(io.LimitReader(r, n))
	fmt.Printf("limit %d: %q %v, left %d\n", n, data, err, r.Len())
}

func main() {
	// FlagSet.Usage: a capture-free literal, then a named function
	fs := flag.NewFlagSet("sub", flag.ContinueOnError)
	n := fs.Int("n", 1, "count")
	fs.Usage = func() { fmt.Println("sub usage") }
	err := fs.Parse([]string{"-n", "5", "-bad"})
	fmt.Println("sub:", err, *n)
	fs.Usage = setUsage
	if fs.Usage != nil {
		fs.Usage()
	}
	err = fs.Parse([]string{"-h"})
	fmt.Println("help:", err == flag.ErrHelp)

	// no Usage: the default message (stderr)
	plain := flag.NewFlagSet("plain", flag.ContinueOnError)
	fmt.Println("plain:", plain.Parse([]string{"-y"}))

	// io.LimitReader
	readLimited("hello, world", 5)
	readLimited("hello", 100)
	readLimited("", 3)

	// return os.Open(name) as an io.ReadCloser, and through a literal
	if err := os.WriteFile("data.txt", []byte("line one\nline two\n"), 0o644); err != nil {
		fmt.Println(err)
		return
	}
	f, err := open("data.txt")
	if err != nil {
		fmt.Println(err)
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, 8))
	fmt.Printf("%q %v\n", data, err)
	fmt.Println("close:", f.Close())
	opener := func(name string) (io.ReadCloser, error) {
		return os.Open(name)
	}
	if _, err := opener("missing.txt"); err != nil {
		fmt.Println("missing:", err != nil)
	}
	g, err := opener("data.txt")
	if err == nil {
		all, _ := io.ReadAll(g)
		fmt.Println(len(all), g.Close())
	}

	// flag.Usage: called directly, then by Parse on -q (exit status 2)
	flag.Usage = usage
	flag.Usage()
	flag.Parse()
	fmt.Println("not reached", flag.Args())
}
