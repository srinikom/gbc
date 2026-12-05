package driver_test

import "testing"

// TestStdDifferentialFlag: package flag (M41 T8) against Go's: one
// program built by gbc and by go is run with each argument vector, and
// standard output, standard error (errors and usage text) and the exit
// status must be equal. The program uses every flag kind through the
// command line (handles from flag.Xxx, a global handle, variables bound
// by XxxVar, *p = v), and a FlagSet with ContinueOnError for errors.
func TestStdDifferentialFlag(t *testing.T) {
	src := `package main

import (
	"flag"
	"fmt"
	"time"
)

var verbose = flag.Bool("v", false, "verbose ` + "`output`" + `")

func show(name string, v any) { fmt.Printf("%s=%v\n", name, v) }

func main() {
	s := flag.String("s", "dflt", "a string")
	i := flag.Int("i", 42, "an int")
	i64 := flag.Int64("i64", -1, "an int64")
	u := flag.Uint("u", 7, "a uint")
	u64 := flag.Uint64("u64", 0, "a uint64")
	f := flag.Float64("f", 1.5, "a float")
	d := flag.Duration("d", 2*time.Second, "a duration")
	b := flag.Bool("b", true, "a bool")
	var name string
	flag.StringVar(&name, "name", "world", "who to greet\nsecond line")
	var count int = 3
	flag.IntVar(&count, "count", count, "how many")
	var ratio float64
	flag.Float64Var(&ratio, "ratio", 0, "a ratio")
	var on bool
	flag.BoolVar(&on, "on", false, "switch")
	var wait time.Duration
	flag.DurationVar(&wait, "wait", 0, "wait time")
	var big uint64
	flag.Uint64Var(&big, "big", 18446744073709551615, "big")
	var n64 int64
	flag.Int64Var(&n64, "n64", 0, "n64")
	var small uint
	flag.UintVar(&small, "small", 0, "small")
	flag.Parse()
	show("v", *verbose)
	show("s", *s)
	show("i", *i)
	show("i64", *i64)
	show("u", *u)
	show("u64", *u64)
	show("f", *f)
	show("d", *d)
	show("b", *b)
	show("name", name)
	show("count", count)
	show("ratio", ratio)
	show("on", on)
	show("wait", wait)
	show("big", big)
	show("n64", n64)
	show("small", small)
	fmt.Println("args:", flag.Args(), flag.NArg(), flag.Arg(0), flag.Arg(5), flag.NFlag(), flag.Parsed())
	*s = *s + "!"
	name = "<" + name + ">"
	count = count * 2
	fmt.Println(*s, name, count)
	fmt.Println(flag.Set("i", "100"))
	fmt.Println(*i, flag.Set("nope", "1"))
	fmt.Println(flag.Set("i", "x"))
	fmt.Println(*i)

	fs := flag.NewFlagSet("sub", flag.ContinueOnError)
	level := fs.Int("level", 1, "level")
	quiet := fs.Bool("q", false, "quiet")
	for _, args := range [][]string{
		{"-level", "3", "x"},
		{"-level=4", "-q", "--", "-q"},
		{"-q=false", "-level", "0x1f"},
		{"-level"},
		{"-level", "abc"},
		{"-level", "99999999999999999999"},
		{"-q=maybe"},
		{"-nope"},
		{"---x"},
		{"-=x"},
		{"-h"},
		{"-help"},
		{"plain", "-level", "5"},
		{"-", "-level", "5"},
	} {
		err := fs.Parse(args)
		fmt.Println(args, "->", err, *level, *quiet, fs.Args(), fs.NArg(), fs.NFlag())
	}
	fmt.Println(fs.Name(), fs.ErrorHandling() == flag.ContinueOnError)
	fs.PrintDefaults()
	flag.PrintDefaults()
}
`
	run := goDiffProgram(t, src, nil)
	for _, args := range [][]string{
		{},
		{"-s", "x", "-i=5", "-i64", "-9", "-u", "3", "-u64=12", "-f", "2.25", "-d", "1m30s", "-b=false", "-v", "a", "b"},
		{"--name=Bob", "-count", "7", "-ratio=0.5", "-on", "-wait", "250ms", "-big", "1", "-n64=-3", "-small", "9", "--", "-s", "x"},
		{"-i", "0x10", "-u64", "0b101", "-i64", "0o17", "rest"},
		{"-i"},
		{"-i", "abc"},
		{"-i", "99999999999999999999"},
		{"-u", "-1"},
		{"-b=maybe"},
		{"-d", "5"},
		{"-unknown"},
		{"-h"},
		{"-help"},
		{"--"},
		{"-", "x"},
	} {
		run(args...)
	}
}
