package main

// Go's fuzz function must not call *F methods (f.Fail, f.Helper and
// f.Skipped panic; f.Name and f.Failed are allowed). In GBC the fuzz
// function cannot borrow f while F.Fuzz holds it mutably, so every use
// is rejected (M52 T8).

import (
	"fmt"
	"testing"
)

func FuzzUsesF(f *testing.F) {
	f.Add("x")
	f.Fuzz(func(t *testing.T, s string) {
		f.Log(s)     // CANNOT "f.Log is called inside the fuzz function, which cannot borrow the F while F.Fuzz runs"
		_ = f.Name() // CANNOT "f.Name is called inside the fuzz function"
	})
}

func main() { fmt.Println("fuzz") }
