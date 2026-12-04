package main

// Rejected uses of os/io/bufio (docs/design/0015-stdlib-io.md).

import (
	"bufio"
	"fmt"
	"os"
)

// A scanner cannot outlive the file it borrows.
func leakScanner(name string) *bufio.Scanner {
	f, _ := os.Open(name)
	sc := bufio.NewScanner(f)
	return sc // ERROR lifetime "cannot return a reference to local variable f"
}

// Closing (a mutable use) while a reader borrows the file.
func closeWhileBorrowed(f *os.File) {
	r := bufio.NewReader(f)
	f.Close() // ERROR borrow "cannot borrow *f as mutable because it is also borrowed as shared"
	r.ReadByte()
}

// Moving the file while a scanner borrows it.
func moveWhileBorrowed(f *os.File) {
	sc := bufio.NewScanner(f)
	//gbc:move
	g := f // ERROR borrow "cannot move out of f because it is borrowed"
	_ = g
	sc.Scan()
}

// Bytes borrows the scanner until the next Scan.
func bytesAfterScan(f *os.File) {
	sc := bufio.NewScanner(f)
	sc.Scan()
	b := sc.Bytes()
	sc.Scan() // ERROR borrow "cannot borrow sc as mutable because it is also borrowed as shared"
	fmt.Println(len(b))
}

// Use after move.
func useAfterMove(f *os.File) {
	//gbc:move
	g := f
	_ = g
	f.WriteString("x") // ERROR move "use of moved value: f"
}

func globals() {
	os.Args = nil    // ERROR mutability "cannot assign to os.Args: package-level variables are read-only"
	os.Stdin.Close() // ERROR mutability "cannot borrow os.Stdin (part of package-level variable os.Stdin) as mutable"
	//gbc:move
	a := os.Args // ERROR move "cannot move out of package-level variable os.Args"
	_ = a
}

func main() {}
