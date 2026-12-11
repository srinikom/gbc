package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"
)

// A library pointer GBC holds as a value (never nil) must be assigned
// on every path before it is used (maintenance fix of 2026-12-10).
func main() {
	var b *strings.Builder
	fmt.Println(b.Len()) // CANNOT "b may be nil here"

	var w *bufio.Writer
	if len(os.Args) > 3 {
		w = bufio.NewWriter(os.Stdout)
	}
	w.Flush() // CANNOT "w may be nil here"

	var r *log.Logger
	for _, s := range os.Args {
		r = log.New(os.Stdout, s, 0)
	}
	r.Println("x") // CANNOT "r may be nil here"

	var r2 *log.Logger
	switch len(os.Args) {
	case 0:
		r2 = log.New(os.Stdout, "none", 0)
	case 1:
		r2 = log.New(os.Stdout, "one", 0)
	}
	r2.Println("x") // CANNOT "r2 may be nil here"

	var r3 *log.Logger
	go func() {
		r3.Println("x") // CANNOT "r3 may be nil here"
	}()
	r3 = log.New(os.Stdout, "late", 0)

	var r4 *log.Logger
	if len(os.Args) > 7 {
		goto L
	}
	r4 = log.New(os.Stdout, "x", 0)
L:
	r4.Println("x") // CANNOT "r4 may be nil here"

	// &r5 passed to a function that is not errors.As or a forwarder of
	// it is a use while r5 is nil (fix 2026-12-10: only errors.As
	// targets and their forwarders' are exempt)
	var r5 *log.Logger
	setLogger(&r5) // CANNOT "r5 may be nil here"
	r5.Println("x")
}

func setLogger(p **log.Logger) { *p = log.New(os.Stdout, "set", 0) }
