// gocompat
package main

// defer f.Close() of an *os.File (docs/design/0016-translator.md): the
// defer is dropped only where the file's destructor closes it when Go's
// deferred call would (f an owning local of the deferring function). A
// helper that borrows the file and defers its Close closes it when the
// helper returns, as in Go, so the caller's later write fails
// (maintenance fix 2026-12-06: the defer was dropped and the write
// succeeded). A trailing comment on the dropped defer stays a comment.

import (
	"fmt"
	"os"
)

// writeHeader borrows f and closes it on return.
func writeHeader(f *os.File) error {
	defer f.Close()
	_, err := f.WriteString("name,score\n")
	return err
}

// closeInLiteral closes a file the literal borrows when the literal
// returns.
func closeInLiteral(f *os.File) {
	func() {
		defer f.Close()
		_, err := f.WriteString("x\n")
		fmt.Println("literal write error:", err != nil)
	}()
	_, err := f.WriteString("y\n")
	fmt.Println("after literal write error:", err != nil)
}

// capturedOwned: the literal's defer closes the file its caller owns.
func capturedOwned(dir string) {
	f, err := os.CreateTemp(dir, "captured-*.txt")
	if err != nil {
		panic(err)
	}
	func() {
		defer f.Close()
		_, err := f.WriteString("x\n")
		fmt.Println("captured write error:", err != nil)
	}()
	_, err = f.WriteString("y\n")
	fmt.Println("after captured write error:", err != nil)
}

func borrowed(dir string) {
	f, err := os.CreateTemp(dir, "borrowed-*.csv")
	if err != nil {
		panic(err)
	}
	if err := writeHeader(f); err != nil {
		panic(err)
	}
	_, err = f.WriteString("ada,98\n") // f was closed inside writeHeader
	fmt.Println("borrowed: write error:", err != nil)
	fmt.Println("borrowed: second close error:", f.Close() != nil)
}

func owned(dir string) string {
	f, err := os.CreateTemp(dir, "owned-*.csv")
	if err != nil {
		panic(err)
	}
	defer f.Close() // the owner closes it, exactly once, at the end

	if _, err := f.WriteString("name,score\n"); err != nil {
		panic(err)
	}
	_, err = f.WriteString("ada,98\n")
	fmt.Println("owned: write error:", err != nil)
	return f.Name()
}

func main() {
	dir, err := os.MkdirTemp("", "defer-close-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	borrowed(dir)
	name := owned(dir)
	data, err := os.ReadFile(name)
	fmt.Printf("owned: %q %v\n", data, err)
	g, err := os.CreateTemp(dir, "literal-*.txt")
	if err != nil {
		panic(err)
	}
	closeInLiteral(g)
	capturedOwned(dir)
}
