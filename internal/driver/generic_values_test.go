package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestGenericValueInstances: an instance of a generic function is one C
// function whether it is called, used as a function value, or both
// (docs/design/0029-generic-function-values.md decision 1).
func TestGenericValueInstances(t *testing.T) {
	src := `package main

import "fmt"

func Double[T ~int | ~int64 | ~float64](x T) T { return x + x }

func twice[T ~int | ~int64 | ~float64](f func(T) T, x T) T { return f(f(x)) }

func main() {
	a := Double[int] // value and calls
	fmt.Println(a(1), Double[int](2), Double(3), twice(Double[int], 4))
	b := Double[float64] // value only
	fmt.Println(b(1.5))
	fmt.Println(Double[int64](3)) // call only
}
`
	file := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := CompilePaths([]string{file})
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	defs := regexp.MustCompile(`(?m)^[^\s/].*\bF_Double_u005b(\w+?)_u005d\([^;{]*\{$`).FindAllStringSubmatch(res.C, -1)
	count := map[string]int{}
	for _, d := range defs {
		count[d[1]]++
	}
	want := map[string]int{"int": 1, "float64": 1, "int64": 1}
	if len(count) != len(want) {
		t.Errorf("instances defined: %v, want %v", count, want)
	}
	for k, n := range want {
		if count[k] != n {
			t.Errorf("Double[%s] defined %d times, want %d (all: %v)", k, count[k], n, count)
		}
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(res.Out, exe, BuildOptions{Opt: "-O0", LeakCheck: true}); err != nil {
		t.Fatal(err)
	}
}
