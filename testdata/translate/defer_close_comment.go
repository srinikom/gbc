package main

// A trailing comment on a dropped defer f.Close() stays a comment and the
// translation parses (maintenance fix 2026-12-06: the closing text of a
// defer rewrite that also wrapped the deleted statement was left behind).

import (
	"fmt"
	"os"
)

// writeHeader only borrows f: it writes, and leaves closing to the owner.
func writeHeader(f *os.File) error {
	_, err := f.WriteString("name,score\n")
	return err
}

func main() {
	f, err := os.CreateTemp("", "scores-*.csv")
	if err != nil {
		panic(err)
	}
	defer os.Remove(f.Name())
	defer f.Close() // the owner closes it, exactly once, at the end

	if err := writeHeader(f); err != nil {
		panic(err)
	}
	_, err = f.WriteString("ada,98\n")
	fmt.Println("write error:", err != nil)
}
