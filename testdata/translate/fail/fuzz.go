package main

// Fuzz functions GBC cannot adapt (M52 T8, 0040 "Fuzz targets as seed
// tests"): the translator writes an adapter around a literal passed to
// f.Fuzz, for the argument types fuzzing supports.

import (
	"fmt"
	"testing"
)

type name string

func FuzzVar(f *testing.F) {
	ff := func(t *testing.T, s string) {}
	f.Fuzz(ff) // CANNOT "f.Fuzz takes a function literal in GBC"
}

func FuzzNamed(f *testing.F) {
	f.Fuzz(func(t *testing.T, n name) {}) // CANNOT "fuzz argument n of type name: GBC fuzzes []byte, string, bool, float32, float64 and the integer types"
}

func FuzzComplex(f *testing.F) {
	f.Fuzz(func(t *testing.T, x complex128) {}) // CANNOT "fuzz argument x of type complex128"
}

func FuzzNoT(f *testing.F) {
	f.Fuzz(func(s string) {}) // CANNOT "a fuzz function must take a *testing.T and the fuzzed values"
}

func main() { fmt.Println("fuzz") }
