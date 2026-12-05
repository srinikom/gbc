package driver_test

import (
	"regexp"
	"testing"
)

// TestStdDifferentialLog: package log (M41 T9) against Go's. One program
// built by gbc and by go logs through the standard logger and through
// Loggers writing to os.Stdout and a bytes.Buffer, with every flag and
// prefix placement; arguments select Fatal*, Panic* and Output. Dates and
// times are compared by shape (2009/01/23, 01:23:23, .123123), the rest
// of standard output and standard error and the exit status exactly.
func TestStdDifferentialLog(t *testing.T) {
	src := `package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
)

func main() {
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	fmt.Println(log.Flags() == log.LstdFlags, log.Prefix() == "")
	log.Println("standard", 1, true)
	flags := []int{0, log.Ldate, log.Ltime, log.Lmicroseconds, log.Ldate | log.Lmicroseconds,
		log.LstdFlags | log.LUTC, log.Lshortfile, log.Llongfile | log.Lshortfile,
		log.Lmsgprefix, log.Lmsgprefix | log.Lshortfile | log.Ltime, log.LstdFlags | log.Lmsgprefix}
	for i, f := range flags {
		log.SetFlags(f)
		if i%2 == 1 {
			log.SetPrefix("[app] ")
		} else {
			log.SetPrefix("")
		}
		log.Printf("flags %d: %s", f, "msg")
		log.Print("print", 2, "x", 3, 4)
		log.Println("println", 2, "x")
		log.Print("ends with newline\n")
		log.Print("")
		fmt.Println(log.Flags(), log.Prefix())
	}
	log.SetFlags(log.Lshortfile)
	log.SetPrefix("std: ")
	log.Output(1, "output")

	out := log.New(os.Stdout, "out: ", log.Lshortfile|log.Lmsgprefix)
	out.Println("to stdout", out.Flags(), out.Prefix())
	out.SetFlags(log.Ltime)
	out.SetPrefix("OUT ")
	out.Printf("%05.1f|%q", 3.14159, "q")
	out.Output(2, "out output")

	var buf bytes.Buffer
	bl := log.New(&buf, "", 0)
	bl.Print("a")
	bl.Println("b", 1)
	bl.SetFlags(log.Lshortfile | log.Ldate)
	bl.Printf("c %v %x", 1.5, "hi")
	fmt.Printf("buffer %d bytes:\n%s", buf.Len(), buf.String())
	bl.SetOutput(os.Stdout)
	bl.Print("now to stdout")

	switch mode {
	case "fatal":
		log.Fatal("fatal", 1)
	case "fatalf":
		log.Fatalf("fatalf %d", 2)
	case "fatalln":
		out.Fatalln("fatalln", 3)
	case "panic":
		log.Panic("panic", 4)
	case "panicf":
		out.Panicf("panicf %d", 5)
	case "panicln":
		bl.Panicln("panicln", 6)
	}
	fmt.Println("done")
}
`
	date := regexp.MustCompile(`\d{4}/\d\d/\d\d `)
	clock := regexp.MustCompile(`\d\d:\d\d:\d\d(\.\d{6})? `)
	norm := func(s string) string {
		s = date.ReplaceAllString(s, "YYYY/MM/DD ")
		return clock.ReplaceAllStringFunc(s, func(m string) string {
			if len(m) > 9 {
				return "hh:mm:ss.uuuuuu "
			}
			return "hh:mm:ss "
		})
	}
	run := goDiffProgram(t, src, norm)
	for _, mode := range []string{"", "fatal", "fatalf", "fatalln", "panic", "panicf", "panicln"} {
		run(mode)
	}
}
