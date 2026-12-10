package driver_test

import "testing"

// TestStdDifferentialFlagUsage: flag.Usage and FlagSet.Usage replaced
// by named functions and capture-free literals (docs/design/0072-
// translator-corpus-gaps-4.md decision 7a), io.LimitReader (7b) and a
// multi-value return into an io.ReadCloser result (7k) against Go's:
// standard output, standard error and exit status must be equal for
// each argument vector (usage on an unknown flag, -h, a usage that
// exits itself, a missing value).
func TestStdDifferentialFlagUsage(t *testing.T) {
	src := `package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

var (
	n    = flag.Int("n", 3, "bytes to read")
	exit = flag.Bool("exit", false, "exit from usage")
)

func usage() {
	fmt.Fprintf(os.Stderr, "usage: prog [-n N] [-exit] words...\n")
	flag.PrintDefaults()
	if *exit {
		os.Exit(7)
	}
}

func subUsage() { fmt.Fprintln(os.Stderr, "sub: custom usage") }

func open(name string) (io.ReadCloser, error) {
	return os.Open(name)
}

func main() {
	flag.Usage = usage
	flag.Parse()
	text := strings.Join(flag.Args(), " ")
	r := strings.NewReader(text)
	data, err := io.ReadAll(io.LimitReader(r, int64(*n)))
	fmt.Printf("%q %v %d\n", data, err, r.Len())
	rest, err := io.ReadAll(io.LimitReader(r, 1<<20))
	fmt.Printf("%q %v\n", rest, err)

	fs := flag.NewFlagSet("sub", flag.ContinueOnError)
	fs.Bool("q", false, "quiet")
	for _, args := range [][]string{{"-q"}, {"-z"}, {"-h"}} {
		fmt.Println(args, fs.Parse(args))
	}
	fs.Usage = subUsage
	fmt.Println(fs.Parse([]string{"-z"}))
	fs.Usage = func() { fmt.Println("sub: literal usage") }
	fmt.Println(fs.Parse([]string{"-help"}))
	fs.Usage()

	if _, err := open("no-such-file"); err != nil {
		fmt.Println("open failed")
	}
	f, err := open("prog")
	if err == nil {
		head, _ := io.ReadAll(io.LimitReader(f, 4))
		fmt.Println(len(head), f.Close())
	}
	flag.Usage()
}
`
	run := goDiffProgram(t, src, nil)
	for _, args := range [][]string{
		{},
		{"-n", "5", "hello", "world"},
		{"-n=100", "short"},
		{"-n=0", "x"},
		{"-bad"},
		{"-exit", "-bad"},
		{"-h"},
		{"-help", "-exit"},
		{"-n"},
		{"-n", "x"},
	} {
		run(args...)
	}
}
