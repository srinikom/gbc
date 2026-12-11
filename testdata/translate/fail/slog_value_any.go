package main

// A slog.Value owns the value it holds (M99 T10,
// docs/design/0078-os-net-http-slog-coverage.md decision 7 (a)):
// Value.Any returns a borrow, and Go code that keeps the result past
// the Value needs a copy, which an any does not have: its dynamic type
// may not be cloneable (0039), so an owned interface cannot be made
// from the borrow.

import (
	"fmt"
	"log/slog"
	"os"
)

type Holder struct{ v any }

func keep(v slog.Value) Holder {
	return Holder{v.Any()} // CANNOT "an owned interface value cannot be made from a reference"
}

func main() {
	f, _ := os.Open("/dev/null")
	h := keep(slog.AnyValue(f))
	fmt.Println(h.v != nil)
}
