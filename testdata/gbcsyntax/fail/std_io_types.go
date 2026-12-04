//go:build gbc

package main

// Rejected uses of fmt.Fprint* and os globals (docs/design/0015-stdlib-io.md);
// borrow errors are in std_io.go.

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func writers() {
	var sb strings.Builder
	w := bufio.NewWriter(&sb) // ERROR type "strings.Builder does not implement io.Writer (method Write has receiver mut[strings.Builder]"
	_ = w
	fmt.Fprintf(&sb, "%d", 1)    // ERROR mutability "cannot write to &sb with fmt.Fprintf: the Write method of strings.Builder is mutating"
	fmt.Fprintln(sb, "by value") // ERROR type "cannot use sb (type strings.Builder) as the writer of fmt.Fprintln: pass a borrow"
	n := 3
	fmt.Fprint(&n, "no Write method") // ERROR type "int has no Write(view[byte]) (int, error) method"
	bw := bufio.NewWriter(&os.Stdout)
	fmt.Fprint(&bw, "Write is mutating")       // ERROR mutability "the Write method of bufio.Writer[a] is mutating"
	defer fmt.Fprintln(&os.Stdout, "deferred") // ERROR unsupported "defer of fmt.Fprintln is not supported"
}

func main() {}
