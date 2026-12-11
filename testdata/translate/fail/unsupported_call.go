package main

// A use of a library function marked //gbc:unsupported is a translate
// error at the call (M82 T1). (Until M82 T4 this fixture called
// color.ModelFunc, which now takes a static function parameter.)

import (
	"os"
	"text/tabwriter"
)

func main() {
	var w tabwriter.Writer
	w.Init(os.Stdout, 0, 8, 1, ' ', 0) // CANNOT "call of tabwriter.Init, which is //gbc:unsupported: \"a zero Writer has no output to borrow; use NewWriter\""
	w.Flush()
}
